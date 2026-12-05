// Package httpapi implements the HTTP surface of m3m0s serve, as per
// docs/api-contract.md: POST /api/v1/memories, GET /api/v1/memories/pending/:id
// (D26, asynchronous Add), POST /api/v1/search, GET /api/v1/recent,
// GET /api/v1/stats, GET /api/v1/memories/:id, PATCH /api/v1/memories/:id,
// DELETE /api/v1/memories(/:id), GET /api/v1/jobs, POST /api/v1/jobs/:name/run,
// PATCH /api/v1/jobs/:name (D27), GET /api/v1/preview/injection (D29),
// GET /health (unprefixed, on purpose), and the embedded WebUI served at "/".
package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/auth"
	"github.com/rafaelvieiras/m3m0s/internal/chat"
	"github.com/rafaelvieiras/m3m0s/internal/idgen"
	"github.com/rafaelvieiras/m3m0s/internal/jobs"
	"github.com/rafaelvieiras/m3m0s/internal/mcpserver"
	"github.com/rafaelvieiras/m3m0s/internal/redact"
	"github.com/rafaelvieiras/m3m0s/internal/schema"
	"github.com/rafaelvieiras/m3m0s/internal/sqlstore"
	"github.com/rafaelvieiras/m3m0s/internal/store"
)

// Backend identifies the storage backend, exposed in GET /stats; SQLite
// since D28 (docs/decisions/), replacing chromem-go.
const Backend = "sqlite + OpenAI embeddings"

// Server builds the HTTP mux on top of a MemoryStore and an API key Store.
type Server struct {
	store       *store.MemoryStore
	keys        *auth.Store
	accounts    *auth.Accounts // username/password accounts (D35)
	webUIAssets fs.FS
	chat        *chat.Client // nil disables POST /api/v1/chat (D23)
	startTime   time.Time    // used by GET /stats (telemetry, uptimeSeconds)

	// addSyncTimeout and pendingAdds implement the asynchronous Add (D26,
	// docs/decisions/): addSyncTimeout <= 0 preserves the usual synchronous
	// behavior (escape hatch), any value > 0 is how long handleAdd waits
	// before degrading to 202 + poll on GET /memories/pending/:id
	// (pendingadd.go).
	addSyncTimeout time.Duration
	pendingAdds    *pendingAddTracker
	ingest         *ingestQueue // durable queue + worker pool (D40)

	// jobsSched/db back GET/POST/PATCH /api/v1/jobs* (D27,
	// docs/decisions/). A nil jobsSched disables the 3 routes (same pattern
	// as a nil chat disabling POST /api/v1/chat), useful for tests that do
	// not care about jobs. A nil db disables persistence of
	// PATCH /api/v1/jobs/:name (the in-memory change via
	// Scheduler.SetInterval still works, it just does not survive a
	// restart). Since D28 it is the same *sqlstore.DB the MemoryStore uses,
	// no longer a separate jobs-config.json path.
	jobsSched *jobs.Scheduler
	db        *sqlstore.DB

	// mcp configures the native MCP endpoint at POST /mcp (D54).
	mcp mcpserver.HTTPOptions
}

// SetMCPOptions configures the native MCP Streamable HTTP endpoint (D54):
// read-only mode and extra allowed browser origins.
func (s *Server) SetMCPOptions(o mcpserver.HTTPOptions) { s.mcp = o }

// New creates the Server. webUIAssets is the dist/ filesystem (already
// "stripped" via fs.Sub by the caller, see cmd/m3m0s/serve.go) used to serve
// the embedded WebUI at "/"; it may be nil (no handler is registered at "/",
// useful for tests that do not care about static files,
// docs/api-contract.md). chatClient is optional (nil disables the WebUI chat,
// D23; M3M0S_CHAT_API_KEY/M3M0S_EXTRACT_API_KEY missing in
// cmd/m3m0s/serve.go). addSyncTimeout controls the asynchronous Add (D26);
// <= 0 preserves the usual 100% synchronous behavior. jobsSched/db are
// optional (D27); see the comment on the Server struct above.
func New(memStore *store.MemoryStore, keyStore *auth.Store, webUIAssets fs.FS, chatClient *chat.Client, addSyncTimeout time.Duration, jobsSched *jobs.Scheduler, db *sqlstore.DB) *Server {
	pending := newPendingAddTracker()
	return &Server{
		ingest:         newIngestQueue(memStore.DB(), memStore, pending),
		store:          memStore,
		keys:           keyStore,
		accounts:       auth.NewAccounts(memStore.DB()),
		webUIAssets:    webUIAssets,
		chat:           chatClient,
		startTime:      time.Now(),
		addSyncTimeout: addSyncTimeout,
		pendingAdds:    pending,
		jobsSched:      jobsSched,
		db:             db,
	}
}

// Handler returns the http.Handler ready to be plugged into an http.Server.
// Every API operation lives under /api/v1, except /health, deliberately left
// at the root for infra/orchestrator probes that expect a fixed path without
// an embedded version (docs/api-contract.md, section "Prefixo /api/v1 e WebUI
// embutida").
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /api/v1/memories", s.withAuth(s.handleAdd))
	mux.HandleFunc("GET /api/v1/memories/pending/{id}", s.withAuth(s.handlePendingAdd))
	mux.HandleFunc("POST /api/v1/search", s.withAuth(s.handleSearch))
	mux.HandleFunc("GET /api/v1/recent", s.withAuth(s.handleRecent))
	mux.HandleFunc("GET /api/v1/preview/injection", s.withAuth(s.handlePreviewInjection))
	mux.HandleFunc("GET /api/v1/stats", s.withAuth(s.handleStats))
	mux.HandleFunc("GET /api/v1/memories/{id}", s.withAuth(s.handleGet))
	mux.HandleFunc("PATCH /api/v1/memories/{id}", s.withAuth(s.handleUpdate))
	mux.HandleFunc("GET /api/v1/memories/trash", s.withAuth(s.handleTrashList))
	mux.HandleFunc("DELETE /api/v1/memories/trash", s.withAuth(s.handleTrashEmpty))
	mux.HandleFunc("DELETE /api/v1/memories/trash/{id}", s.withAuth(s.handleTrashPurge))
	mux.HandleFunc("DELETE /api/v1/memories/{id}", s.withAuth(s.handleDeleteByID))
	mux.HandleFunc("DELETE /api/v1/memories", s.withAuth(s.handleDeleteByFilePath))
	mux.HandleFunc("POST /api/v1/memories/forget-sweep", s.withAuth(s.handleForgetSweep))
	mux.HandleFunc("POST /api/v1/memories/{id}/restore", s.withAuth(s.handleRestore))
	mux.HandleFunc("GET /api/v1/embedding-config", s.withAuth(s.handleEmbeddingConfigGet))
	mux.HandleFunc("PUT /api/v1/embedding-config", s.withAuth(s.handleEmbeddingConfigPut))
	mux.HandleFunc("POST /api/v1/embedding-config/reembed/estimate", s.withAuth(s.handleReembedEstimate))
	mux.HandleFunc("GET /api/v1/embedding-config/reembed", s.withAuth(s.handleReembedStatus))
	mux.HandleFunc("POST /api/v1/embedding-config/reembed", s.withAuth(s.handleReembedStart))
	mux.HandleFunc("DELETE /api/v1/embedding-config/reembed", s.withAuth(s.handleReembedCancel))
	mux.HandleFunc("GET /api/v1/domains", s.withAuth(s.handleDomainsList))
	mux.HandleFunc("POST /api/v1/domains/remap", s.withAuth(s.handleDomainsRemap))
	mux.HandleFunc("GET /api/v1/insights/overview", s.withAuth(s.handleInsightsOverview))
	mux.HandleFunc("GET /api/v1/insights/hygiene", s.withAuth(s.handleInsightsHygiene))
	mux.HandleFunc("POST /api/v1/insights/hygiene/run", s.withAuth(s.handleInsightsHygieneRun))
	mux.HandleFunc("POST /api/v1/insights/hygiene/cancel", s.withAuth(s.handleInsightsHygieneCancel))
	mux.HandleFunc("GET /api/v1/kinds/sample", s.withAuth(s.handleKindSample))
	mux.HandleFunc("POST /api/v1/kinds/backfill/estimate", s.withAuth(s.handleKindBackfillEstimate))
	mux.HandleFunc("GET /api/v1/kinds/backfill", s.withAuth(s.handleKindBackfillStatus))
	mux.HandleFunc("POST /api/v1/kinds/backfill", s.withAuth(s.handleKindBackfillStart))
	mux.HandleFunc("DELETE /api/v1/kinds/backfill", s.withAuth(s.handleKindBackfillCancel))
	mux.HandleFunc("POST /api/v1/chat", s.withAuth(s.handleChat))
	mux.HandleFunc("GET /api/v1/jobs", s.withAuth(s.handleJobsList))
	mux.HandleFunc("POST /api/v1/jobs/{name}/run", s.withAuth(s.handleJobRun))
	mux.HandleFunc("PATCH /api/v1/jobs/{name}", s.withAuth(s.handleJobSetInterval))
	mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/v1/auth/onboard", s.handleOnboard)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.handleMe)
	mux.HandleFunc("GET /api/v1/auth/reset", s.handleResetInfo)
	mux.HandleFunc("POST /api/v1/auth/reset", s.handleResetPassword)
	mux.HandleFunc("POST /api/v1/keys", s.withAuth(s.handleKeyCreate))
	mux.HandleFunc("GET /api/v1/users", s.withAPIKey(s.handleUsersList))
	mux.HandleFunc("POST /api/v1/users", s.withAPIKey(s.handleUserCreate))
	mux.HandleFunc("POST /api/v1/users/{username}/reset", s.withAPIKey(s.handleUserReset))
	mux.HandleFunc("DELETE /api/v1/users/{username}", s.withAPIKey(s.handleUserDelete))
	// Native MCP Streamable HTTP endpoint (D54). API keys only: it is a
	// machine interface, so browser sessions and CSRF do not apply. The tools
	// call the mux above in-process with the caller's own token.
	mux.Handle("/mcp", s.withAPIKey(mcpserver.NewHTTPHandler(mux, s.mcp).ServeHTTP))
	if s.webUIAssets != nil {
		// No withAuth: the static assets (HTML/JS/CSS) are public; auth
		// happens client-side via Authorization: Bearer against /api/v1/*
		// (docs/api-contract.md).
		mux.Handle("/", spaHandler(s.webUIAssets))
	}
	return withCORS(mux)
}

// spaHandler serves asset files directly when the requested path exists, and
// falls back to index.html in any other case; this is needed for the TanStack
// Router client-side routes to work on refresh/direct link (e.g. GET
// /entries/mem_abc123 does not exist as a file, but must return the SPA's
// index.html so the router mounts on the client and resolves the route). Since
// this handler is registered at "/" and Go's ServeMux gives precedence to more
// specific patterns, no /api/v1/* or /health route ever reaches here.
func spaHandler(assets fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			fileServer.ServeHTTP(w, r)
			return
		}
		if f, err := assets.Open(name); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// Does not reuse fileServer with a URL.Path rewritten to "/index.html":
		// http.FileServer treats any path ending in "/index.html" as a
		// canonicalization request and answers 301 to "./" (the same logic
		// that avoids duplicate URLs /foo/index.html vs /foo/), which would
		// break exactly the SPA fallback this handler exists to provide.
		// It serves the content directly via ServeContent, which has no such
		// special case.
		serveIndexHTML(w, r, assets)
	})
}

func serveIndexHTML(w http.ResponseWriter, r *http.Request, assets fs.FS) {
	f, err := assets.Open("index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()

	var modTime time.Time
	if stat, err := f.Stat(); err == nil {
		modTime = stat.ModTime()
	}

	rs, ok := f.(io.ReadSeeker)
	if !ok {
		// Does not trust the concrete type returned by fs.Sub/embed.FS beyond
		// the fs.File interface; if it does not implement Seek, read
		// everything into memory (index.html is always small) and serve from
		// a bytes.Reader.
		data, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, "error reading embedded index.html", http.StatusInternalServerError)
			return
		}
		rs = bytes.NewReader(data)
	}
	http.ServeContent(w, r, "index.html", modTime, rs)
}

// withCORS allows cross-origin access for the WebUI (D13), which runs in a
// process and origin separate from m3m0s serve (Vite in dev, a static host in
// production). Safe with `Access-Control-Allow-Origin: *` because auth is an
// explicit Bearer token in the header, never a cookie; there is no ambient
// state for CSRF to exploit, so allowing any origin does not widen the attack
// surface.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Mcp-Session-Id, Mcp-Protocol-Version")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// withAuth requires a valid "Authorization: Bearer <api_key>" or, for the
// WebUI, a valid session cookie (D35; state-changing requests authenticated by
// the cookie must also carry the csrfHeader). See the Auth section of
// docs/api-contract.md. /health is deliberately left out.
func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.validAPIKey(r) {
			next(w, r)
			return
		}
		if _, ok := s.accounts.SessionUser(r.Context(), sessionToken(r)); ok {
			if !safeMethod(r.Method) && !hasCSRF(r) {
				writeError(w, http.StatusForbidden, "csrf", "missing "+csrfHeader+" header")
				return
			}
			next(w, r)
			return
		}
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid API key or session")
	}
}

// withAPIKey is withAuth restricted to API keys: account administration is
// never reachable with a browser session.
func (s *Server) withAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.validAPIKey(r) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid API key")
			return
		}
		next(w, r)
	}
}

// ── /memories ──

// handleAdd implements the asynchronous Add with a short timeout (D26,
// docs/decisions/), meant to support a future feature of automatic memory
// ingestion as the user keeps sending messages, where blocking the caller for
// seconds on every Add (fact extraction via LLM, D12/D18/D19) would be
// unacceptable.
//
// Flow: 1) validate the request as usual; 2) fire store.Add in its own
// goroutine with context.Background(), NEVER r.Context() (the comment below
// explains why); 3) wait up to s.addSyncTimeout (or indefinitely if <= 0, the
// escape hatch that preserves the usual synchronous behavior) for that
// goroutine; 4a) if it finished in time, answer 200 with the usual
// AddResponse (+ the additive Status field); 4b) if not, answer 202 with an
// OperationID pollable at GET /memories/pending/:id; the goroutine keeps
// running and completing the result in the tracker, for whoever queries it
// later.
func (s *Server) handleAdd(w http.ResponseWriter, r *http.Request) {
	var req apitypes.AddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeError(w, http.StatusBadRequest, "content_required", "content is required")
		return
	}
	if err := schema.ValidateDomain(req.Domain); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_domain", err.Error())
		return
	}

	if err := validateProvenance(req.Model, req.Project); err != nil {
		writeError(w, http.StatusBadRequest, err.code, err.Error())
		return
	}

	// D40: persist the (already redacted) request before answering, then let
	// the bounded worker pool run it. The in-memory op only lets this handler
	// wait up to addSyncTimeout without polling the database.
	if s.ingest.full(r.Context()) {
		w.Header().Set("Retry-After", "30")
		writeError(w, http.StatusServiceUnavailable, "queue_full", "ingest queue is full, retry later")
		return
	}
	req.Content = redact.Redact(req.Content).Text
	id := idgen.New("op")
	op := s.pendingAdds.startWithID(id)
	if err := s.ingest.enqueue(r.Context(), id, req); err != nil {
		s.pendingAdds.finish(id)
		writeError(w, http.StatusInternalServerError, "enqueue_failed", err.Error())
		return
	}

	if s.addSyncTimeout > 0 {
		select {
		case <-op.done:
		case <-time.After(s.addSyncTimeout):
			writeJSON(w, http.StatusAccepted, apitypes.AddPendingResponse{
				OperationID: op.id,
				Status:      string(pendingStatusPending),
			})
			return
		}
	} else {
		<-op.done
	}

	status, result, errMsg := op.snapshot()
	if status == pendingStatusFailed {
		writeError(w, http.StatusInternalServerError, "add_failed", errMsg)
		return
	}
	writeJSON(w, http.StatusOK, *result)
}

// buildAddResponse translates store.AddOutput into the public shape of
// apitypes.AddResponse, including the additive Status field (D26).
func buildAddResponse(out store.AddOutput, status string) apitypes.AddResponse {
	entries := make([]apitypes.AddedEntry, 0, len(out.Entries))
	for _, e := range out.Entries {
		entries = append(entries, apitypes.AddedEntry{Entry: e.Entry, Deduped: e.Deduped})
	}
	return apitypes.AddResponse{Entries: entries, Extracted: out.Extracted, Status: status, Filtered: out.Filtered}
}

// handlePendingAdd implements GET /api/v1/memories/pending/:id (D26), a poll
// for the result of an Add that degraded to the asynchronous path (202). 200
// whenever the ID exists (regardless of the status being pending/completed/
// failed); 404 if the ID never existed or has already expired from the
// retention TTL (pendingAddTTL, pendingadd.go).
func (s *Server) handlePendingAdd(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	op, ok := s.pendingAdds.get(id)
	if !ok {
		if resp, found := s.ingest.pollFromDB(r.Context(), id); found {
			writeJSON(w, http.StatusOK, resp)
			return
		}
		writeError(w, http.StatusNotFound, "not_found", "operation not found or expired: "+id)
		return
	}

	status, result, errMsg := op.snapshot()
	resp := apitypes.PendingAddResponse{OperationID: id, Status: string(status)}
	switch status {
	case pendingStatusCompleted:
		resp.Result = result
	case pendingStatusFailed:
		resp.Error = errMsg
	}
	writeJSON(w, http.StatusOK, resp)
}

// ── /search ──

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var req apitypes.SearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		writeError(w, http.StatusBadRequest, "query_required", "query is required")
		return
	}

	filter := store.Filter{
		Domain:         req.Domain,
		DomainCategory: req.DomainCategory,
		Source:         req.Source,
		ExcludeSource:  req.ExcludeSource,
		Agent:          req.Agent,
		Model:          req.Model,
		Project:        req.Project,
		Scope:          req.Scope,
		Tags:           req.Tags,
		Kind:           req.Kind,
		Mode:           req.Mode,
	}
	if err := filter.Validate(); err != nil {
		writeStoreError(w, err)
		return
	}
	switch req.Mode {
	case "", store.ModeHybrid, store.ModeVector, store.ModeKeyword:
	default:
		writeError(w, http.StatusBadRequest, "invalid_mode", "invalid mode: "+req.Mode+" (expected hybrid, vector or keyword)")
		return
	}
	filter.Inject = apitypes.IsInjection(req.Purpose)
	// D60: an injection never spends a slot on a raw fallback; a deliberate
	// lookup keeps them unless it asks otherwise, and IncludeRaw is the
	// escape hatch for debugging a capture.
	filter.ExcludeRaw = req.ExcludeRaw || (filter.Inject && !req.IncludeRaw)
	// D61: the diversity pass is for injections by default; a deliberate
	// lookup keeps the plain ranking unless it asks for it.
	if req.Diversity != nil {
		filter.Diversity = *req.Diversity
	} else if filter.Inject {
		filter.Diversity = searchDiversity()
	}
	results, corrected, err := s.store.SearchCorrected(r.Context(), req.Query, req.Limit, filter, time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "search_failed", err.Error())
		return
	}
	// D59: inside a band of near-equal cosine the newer entry wins.
	results = store.OrderWithRecencyTieBreak(results, searchRecencyWindow())

	results = apitypes.FitTokenBudget(results, req.MaxTokens)
	block := apitypes.BuildContextBlock(results)
	if corrected != "" && block != "" {
		block = "(Searched for \"" + corrected + "\": misspelled terms were corrected.)\n\n" + block
	}
	writeJSON(w, http.StatusOK, apitypes.SearchResponse{
		Results:         results,
		ContextBlock:    block,
		EstimatedTokens: apitypes.EstimateTokens(block),
		CorrectedQuery:  corrected,
	})
}

// ── /recent ──

func (s *Server) handleRecent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 10
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	filter := store.Filter{
		Domain:         q.Get("domain"),
		DomainCategory: q.Get("domainCategory"),
		Source:         q.Get("source"),
		ExcludeSource:  q.Get("excludeSource"),
		Agent:          q.Get("agent"),
		Model:          q.Get("model"),
		Project:        q.Get("project"),
		Scope:          q.Get("scope"),
		Kind:           q.Get("kind"),
		Inject:         apitypes.IsInjection(q.Get("purpose")),
		ExcludeRaw:     truthy(q.Get("excludeRaw")),
		Diversity:      recentDiversity(q),
	}
	if filter.Inject && !truthy(q.Get("includeRaw")) {
		filter.ExcludeRaw = true
	}
	if err := filter.Validate(); err != nil {
		writeStoreError(w, err)
		return
	}

	results := s.store.Recent(limit, filter, time.Now())
	writeJSON(w, http.StatusOK, apitypes.RecentResponse{Results: results})
}

// writeStoreError answers a filter/validation error from the store as a 400
// with its code.
func writeStoreError(w http.ResponseWriter, err error) {
	var verr *store.ValidationError
	if errors.As(err, &verr) {
		writeError(w, http.StatusBadRequest, verr.Code, verr.Message)
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_filter", err.Error())
}

// ── /stats ──

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	count, byCategory := s.store.StatsExcluding(r.URL.Query().Get("excludeSource"))
	enabled, model := s.store.ExtractionInfo()
	var modelPtr *string
	if enabled {
		modelPtr = &model
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	// DiskUsageBytes walks the data directory on every call; if it fails
	// (e.g. permission, dataDir removed at runtime), it does not take down the
	// rest of /stats: it just reports 0 MB and logs, the same pattern already
	// used for classification/extraction failures in internal/store.
	dbBytes, err := s.store.DiskUsageBytes()
	if err != nil {
		log.Printf("m3m0s: failed to compute on-disk database size: %v", err)
	}

	writeJSON(w, http.StatusOK, apitypes.StatsResponse{
		Count:                 count,
		CountByDomainCategory: byCategory,
		CountByProject:        s.store.ProjectCounts(),
		CountBySource:         s.store.SourceCounts(),
		Backend:               Backend,
		Model:                 s.store.EmbeddingModel(),
		Extraction: apitypes.ExtractionInfo{
			Enabled: enabled,
			Model:   modelPtr,
		},
		Telemetry: apitypes.TelemetryInfo{
			ExternalizeCanceled:     s.store.ExternalizeCanceledCount(),
			APIKeyCount:             s.keys.Count(),
			MemoryUsageMB:           bytesToMB(mem.Sys),
			DatabaseSizeMB:          bytesToMB(uint64(dbBytes)),
			UptimeSeconds:           time.Since(s.startTime).Seconds(),
			ExtractionTokensUsed:    s.store.ExtractionTokensUsed(),
			TokensSavedByCompaction: s.store.TokensSavedByCompaction(),
			SoftDeletedCount:        s.store.SoftDeletedCount(),
		},
	})
}

// bytesToMB converts bytes to MB (base 1024, not 1000) rounded to 2 decimal
// places; enough for GET /stats telemetry, without spurious floating-point
// decimals in the JSON.
func bytesToMB(b uint64) float64 {
	return math.Round(float64(b)/(1024*1024)*100) / 100
}

// ── GET /memories/:id (elaboration after Phase 5/D13, docs/api-contract.md, memory_get section) ──

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	entry, err := s.store.Get(id, time.Now())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found: "+id)
			return
		}
		writeError(w, http.StatusInternalServerError, "get_failed", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, entry)
}

// ── PATCH /memories/:id (D13/docs/api-contract.md, memory_update section) ──

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var req apitypes.UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if !req.HasAnyField() {
		writeError(w, http.StatusBadRequest, "no_fields_to_update", "body has no recognized field (content/domain/source/agent/model/project/tags/metadata)")
		return
	}

	patch, err := decodeUpdatePatch(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	entry, err := s.store.Update(r.Context(), id, patch, time.Now())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found: "+id)
			return
		}
		var verr *store.ValidationError
		if errors.As(err, &verr) {
			writeError(w, http.StatusBadRequest, verr.Code, verr.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, "update_failed", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, entry)
}

// decodeUpdatePatch translates the semi-decoded body (json.RawMessage per
// field, see apitypes.UpdateRequest) into the plain-pointer store.UpdatePatch
// that internal/store.Update expects; this is where "present" actually
// becomes "apply" (even if zero-value) and "absent" becomes nil.
// Content/Domain/Source are never "clearable" (only replaceable; non-empty
// validation is left to store.Update); Agent accepts an explicit null (clears
// the agent); Tags/Metadata accept [] / {} (or null) to clear.
// decodeNullableString decodes a string field that also accepts an explicit
// null; null becomes "" (clear).
func decodeNullableString(field string, raw json.RawMessage) (string, error) {
	var v *string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", errors.New("invalid " + field + ": " + err.Error())
	}
	if v == nil {
		return "", nil
	}
	return *v, nil
}

type provenanceError struct {
	code string
	msg  string
}

func (e *provenanceError) Error() string { return e.msg }

// validateProvenance checks the optional model/project of an add request so
// a bad value is a 400 up front, not a failure of the async add.
func validateProvenance(model, project string) *provenanceError {
	if model != "" {
		if err := schema.ValidateModel(model); err != nil {
			return &provenanceError{"invalid_model", err.Error()}
		}
	}
	if project != "" {
		if err := schema.ValidateProject(project); err != nil {
			return &provenanceError{"invalid_project", err.Error()}
		}
	}
	return nil
}

func decodeUpdatePatch(req apitypes.UpdateRequest) (store.UpdatePatch, error) {
	var patch store.UpdatePatch

	if len(req.Content) > 0 {
		var v string
		if err := json.Unmarshal(req.Content, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid content: " + err.Error())
		}
		patch.Content = &v
	}

	if len(req.Domain) > 0 {
		var v string
		if err := json.Unmarshal(req.Domain, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid domain: " + err.Error())
		}
		patch.Domain = &v
	}

	if len(req.Source) > 0 {
		var v string
		if err := json.Unmarshal(req.Source, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid source: " + err.Error())
		}
		patch.Source = &v
	}

	if len(req.Agent) > 0 {
		var v *string
		if err := json.Unmarshal(req.Agent, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid agent: " + err.Error())
		}
		cleared := ""
		if v != nil {
			cleared = *v
		}
		patch.Agent = &cleared
	}

	if len(req.Model) > 0 {
		v, err := decodeNullableString("model", req.Model)
		if err != nil {
			return store.UpdatePatch{}, err
		}
		patch.Model = &v
	}

	if len(req.Project) > 0 {
		v, err := decodeNullableString("project", req.Project)
		if err != nil {
			return store.UpdatePatch{}, err
		}
		patch.Project = &v
	}

	if len(req.Tags) > 0 {
		var v []string
		if err := json.Unmarshal(req.Tags, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid tags: " + err.Error())
		}
		patch.Tags = &v
	}

	if len(req.Metadata) > 0 {
		var v map[string]string
		if err := json.Unmarshal(req.Metadata, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid metadata: " + err.Error())
		}
		patch.Metadata = &v
	}

	if len(req.Kind) > 0 {
		var v string
		if err := json.Unmarshal(req.Kind, &v); err != nil {
			return store.UpdatePatch{}, errors.New("invalid kind: " + err.Error())
		}
		patch.Kind = &v
	}

	return patch, nil
}

// ── DELETE /memories (D11, minimal scope for the watch cascade purge) ──

// handleDeleteByID is the manual delete (D53): a soft delete by default, so
// the memory can be restored from the trash; ?purge=true removes it for good.
func (s *Server) handleDeleteByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	purge := false
	if raw := r.URL.Query().Get("purge"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_purge", "purge must be true or false")
			return
		}
		purge = v
	}

	if purge {
		found, err := s.store.Delete(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "delete_failed", err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "not_found", "memory not found: "+id)
			return
		}
		writeJSON(w, http.StatusOK, apitypes.DeleteByIDResponse{ID: id, Purged: true})
		return
	}

	now := time.Now()
	found, err := s.store.SoftDelete(r.Context(), id, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "delete_failed", err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "memory not found: "+id)
		return
	}
	writeJSON(w, http.StatusOK, apitypes.DeleteByIDResponse{
		ID:        id,
		DeletedAt: now.UTC().Format(time.RFC3339),
		PurgeAt:   now.UTC().Add(store.SoftDeleteGraceDays * 24 * time.Hour).Format(time.RFC3339),
	})
}

// ── /memories/trash (D53) ──

func (s *Server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	items := s.store.Trash()
	out := apitypes.TrashResponse{Items: make([]apitypes.TrashItem, 0, len(items)), GraceDays: store.SoftDeleteGraceDays}
	for _, it := range items {
		ti := apitypes.TrashItem{ID: it.ID, Snippet: it.Snippet, Kind: it.Kind, Domain: it.Domain}
		if !it.DeletedAt.IsZero() {
			ti.DeletedAt = it.DeletedAt.UTC().Format(time.RFC3339)
			ti.PurgeAt = it.PurgeAt.UTC().Format(time.RFC3339)
		}
		out.Items = append(out.Items, ti)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTrashPurge(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	found, err := s.store.PurgeTrashed(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "delete_failed", err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "memory not found in the trash: "+id)
		return
	}
	writeJSON(w, http.StatusOK, apitypes.DeleteByIDResponse{ID: id, Purged: true})
}

func (s *Server) handleTrashEmpty(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.EmptyTrash(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "delete_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apitypes.EmptyTrashResponse{PurgedCount: n})
}

func (s *Server) handleDeleteByFilePath(w http.ResponseWriter, r *http.Request) {
	domain := r.URL.Query().Get("domain")
	filePath := r.URL.Query().Get("filePath")
	if domain == "" || filePath == "" {
		writeError(w, http.StatusBadRequest, "domain_and_filepath_required", "domain and filePath are required")
		return
	}

	count, err := s.store.DeleteByFilePath(r.Context(), domain, filePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "delete_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apitypes.DeleteByFilePathResponse{DeletedCount: count})
}

// ── /memories/forget-sweep and /memories/:id/restore (D22, docs/decisions/, closes A9) ──

func (s *Server) handleForgetSweep(w http.ResponseWriter, r *http.Request) {
	// Optional body: {"dryRun": true} or empty (equivalent to dryRun=false).
	// Unlike handleAdd/handleSearch, which require a body, this endpoint has
	// no required field, so a POST without a body is valid.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	var req apitypes.ForgetSweepRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}

	// D39: the model is configured; a request may only preview another one.
	model, _ := s.store.Retention()
	if req.Model != "" {
		m, perr := store.ParseRetentionModel(req.Model)
		if perr != nil {
			writeError(w, http.StatusBadRequest, "invalid_model", perr.Error())
			return
		}
		if !req.DryRun && m != model {
			writeError(w, http.StatusBadRequest, "model_requires_dry_run",
				"only a dry-run can choose a retention model; the model that deletes is set by M3M0S_RETENTION_MODEL")
			return
		}
		model = m
	}
	result, err := s.store.ForgetSweepModel(r.Context(), req.DryRun, time.Now(), model)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "forget_sweep_failed", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, apitypes.ForgetSweepResponse{
		DryRun:               result.DryRun,
		Model:                string(result.Model),
		Evaluated:            result.Evaluated,
		SoftDeleteCandidates: result.SoftDeleteCandidates,
		HardDeleteCandidates: result.HardDeleteCandidates,
		HardDeleteSpared:     result.HardDeleteSpared,
		SoftDeleted:          result.SoftDeleted,
		HardDeleted:          result.HardDeleted,
	})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	entry, err := s.store.Restore(r.Context(), id, time.Now())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "memory not found or not soft-deleted: "+id)
			return
		}
		writeError(w, http.StatusInternalServerError, "restore_failed", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, entry)
}

// ── /health ──

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ── helpers ──

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body apitypes.ErrorBody
	body.ErrorInfo.Code = code
	body.ErrorInfo.Message = message
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// searchRecencyWindow reads M3M0S_SEARCH_RECENCY_WINDOW (a non-negative
// number; "0" disables it), falling back to store.RecencyWindow (D59).
func searchRecencyWindow() float64 {
	if v := strings.TrimSpace(os.Getenv("M3M0S_SEARCH_RECENCY_WINDOW")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
			return f
		}
	}
	return store.RecencyWindow
}

// searchDiversity reads M3M0S_SEARCH_DIVERSITY — the cosine above which two
// results count as the same fact for the injection block (D61). Unset keeps
// store.DiversityThreshold; "0" or "off" disables the pass. A deliberate
// lookup (no purpose=inject) never reads it: the plain ranking is what a
// person searching expects.
func searchDiversity() float64 {
	raw := strings.TrimSpace(os.Getenv("M3M0S_SEARCH_DIVERSITY"))
	if raw == "" {
		return store.DiversityThreshold
	}
	if strings.EqualFold(raw, "off") {
		return 0
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 0 && f <= 1 {
		return f
	}
	return store.DiversityThreshold
}

// recentDiversity applies the same rule to /recent: the session digest reads
// it with purpose=inject, so the block it builds does not repeat a fact.
func recentDiversity(q url.Values) float64 {
	raw := strings.TrimSpace(q.Get("diversity"))
	if raw == "" {
		if apitypes.IsInjection(q.Get("purpose")) {
			return searchDiversity()
		}
		return 0
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 0 && f <= 1 {
		return f
	}
	return 0
}

// truthy reads a boolean query parameter the way the rest of the API does.
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
