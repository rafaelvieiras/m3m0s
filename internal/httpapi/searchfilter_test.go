package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/store"
)

// addMemoryForTest stores one entry through the store and returns its ID, so
// a test can then tag it (raw fallback) without going through extraction. The
// domain is a parameter because this package's embedding fake returns the
// same vector for every text: two entries in one domain would be merged by
// dedup before the test could look at them.
func addMemoryForTest(t *testing.T, srv *Server, content, domain string) string {
	t.Helper()
	out, err := srv.store.Add(context.Background(), store.AddInput{Content: content, Domain: domain}, time.Now())
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if len(out.Entries) != 1 {
		t.Fatalf("Add stored %d entries, want 1", len(out.Entries))
	}
	return out.Entries[0].Entry.ID
}

func markRawForTest(t *testing.T, srv *Server, id string) {
	t.Helper()
	e, err := srv.store.Get(id, time.Now())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	md := e.Metadata
	md["extraction"] = "no-durable-facts"
	if _, err := srv.store.Update(context.Background(), id, store.UpdatePatch{Metadata: &md}, time.Now()); err != nil {
		t.Fatalf("Update: %v", err)
	}
}

func doSearchRequest(t *testing.T, httpSrv *httptest.Server, rawKey string, req apitypes.SearchRequest) apitypes.SearchResponse {
	t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	r, err := http.NewRequest(http.MethodPost, httpSrv.URL+"/api/v1/search", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+rawKey)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var out apitypes.SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func resultIDs(resp apitypes.SearchResponse) []string {
	out := make([]string, len(resp.Results))
	for i, e := range resp.Results {
		out[i] = e.ID
	}
	return out
}

func hasResultID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// #122 at the HTTP layer: `purpose: "inject"` is what the hooks send, and it
// must not return a raw fallback; the same query without purpose (a
// deliberate lookup) still finds it.
func TestSearchInjectionExcludesRawFallbacks(t *testing.T) {
	srv, rawKey := newTestServerWithExtractor(t, time.Second, nil)
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	rawID := addMemoryForTest(t, srv, "scraped markup kept for audit, no durable fact in it", "code:alpha")
	markRawForTest(t, srv, rawID)
	okID := addMemoryForTest(t, srv, "the release flow is a PR merged into main, then a tag", "code:beta")

	query := "release flow scraped markup kept for audit"
	if got := resultIDs(doSearchRequest(t, httpSrv, rawKey, apitypes.SearchRequest{Query: query, Limit: 10})); !hasResultID(got, rawID) {
		t.Fatalf("plain search dropped the raw entry: %v", got)
	}
	injected := doSearchRequest(t, httpSrv, rawKey, apitypes.SearchRequest{Query: query, Limit: 10, Purpose: apitypes.PurposeInject})
	ids := resultIDs(injected)
	if hasResultID(ids, rawID) {
		t.Fatalf("injection returned the raw entry: %v", ids)
	}
	if !hasResultID(ids, okID) {
		t.Fatalf("injection dropped the extracted entry too: %v", ids)
	}

	// An operator debugging a capture wants the opposite: ask for the raw
	// entries explicitly, even on an injection call.
	withRaw := doSearchRequest(t, httpSrv, rawKey, apitypes.SearchRequest{Query: query, Limit: 10, Purpose: apitypes.PurposeInject, IncludeRaw: true})
	if !hasResultID(resultIDs(withRaw), rawID) {
		t.Fatalf("includeRaw did not bring the raw entry back: %v", resultIDs(withRaw))
	}
	// And a deliberate lookup can ask for them to be dropped.
	filtered := doSearchRequest(t, httpSrv, rawKey, apitypes.SearchRequest{Query: query, Limit: 10, ExcludeRaw: true})
	if hasResultID(resultIDs(filtered), rawID) {
		t.Fatalf("excludeRaw kept the raw entry: %v", resultIDs(filtered))
	}
}

// The response flags a raw fallback so a client does not have to know the
// metadata key.
func TestSearchResponseFlagsRawEntries(t *testing.T) {
	srv, rawKey := newTestServerWithExtractor(t, time.Second, nil)
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	rawID := addMemoryForTest(t, srv, "raw text kept for audit only", "code:alpha")
	markRawForTest(t, srv, rawID)
	resp := doSearchRequest(t, httpSrv, rawKey, apitypes.SearchRequest{Query: "raw text kept for audit", Limit: 10})
	for _, e := range resp.Results {
		if e.ID == rawID && !e.Raw {
			t.Fatalf("raw entry not flagged in the response: %+v", e)
		}
	}
}

// /recent (the session digest) follows the same rule.
func TestRecentInjectionExcludesRawFallbacks(t *testing.T) {
	srv, rawKey := newTestServerWithExtractor(t, time.Second, nil)
	httpSrv := httptest.NewServer(srv.Handler())
	t.Cleanup(httpSrv.Close)

	rawID := addMemoryForTest(t, srv, "raw digest candidate with no fact", "code:alpha")
	markRawForTest(t, srv, rawID)

	get := func(q string) []string {
		r, err := http.NewRequest(http.MethodGet, httpSrv.URL+"/api/v1/recent?limit=10"+q, nil)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		r.Header.Set("Authorization", "Bearer "+rawKey)
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatalf("Do: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		var out apitypes.RecentResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		ids := make([]string, len(out.Results))
		for i, e := range out.Results {
			ids[i] = e.ID
		}
		return ids
	}

	if ids := get(""); !hasResultID(ids, rawID) {
		t.Fatalf("plain recent dropped the raw entry: %v", ids)
	}
	if ids := get("&purpose=inject"); hasResultID(ids, rawID) {
		t.Fatalf("inject recent returned the raw entry: %v", ids)
	}
}

// M3M0S_SEARCH_DIVERSITY is the server-side default, applied only when the
// caller did not ask for a specific value.
func TestSearchDiversityEnv(t *testing.T) {
	t.Setenv("M3M0S_SEARCH_DIVERSITY", "0.9")
	if got := searchDiversity(); got != 0.9 {
		t.Fatalf("searchDiversity = %v, want 0.9", got)
	}
	t.Setenv("M3M0S_SEARCH_DIVERSITY", "off")
	if got := searchDiversity(); got != 0 {
		t.Fatalf("searchDiversity(off) = %v, want 0", got)
	}
	t.Setenv("M3M0S_SEARCH_DIVERSITY", "")
	if got := searchDiversity(); got != store.DiversityThreshold {
		t.Fatalf("searchDiversity(default) = %v, want %v", got, store.DiversityThreshold)
	}
}
