package hook

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/project"
	"github.com/rafaelvieiras/m3m0s/internal/schema"
)

// promptSearchTimeout bounds the synchronous search on every prompt (D44):
// one embedding call plus a local index lookup. Past it the prompt goes
// through without extra context.
const promptSearchTimeout = 4 * time.Second

const (
	promptMinChars      = 20   // shorter prompts ("ok", "pode seguir") carry no topic
	promptQueryMaxChars = 500  // the search query is the head of the prompt
	promptSearchLimit   = 5    // candidates asked from the server
	promptMaxInjected   = 3    // entries injected per prompt
	promptTokenBudget   = 500  // estimated tokens injected per prompt
	promptDefaultScore  = 0.55 // cosine floor; see D44 and D56
	promptForeignBoost  = 0.10 // extra floor for memories of another code project
)

// promptMinScore reads M3M0S_PROMPT_MIN_SCORE (0..1), falling back to
// promptDefaultScore.
func promptMinScore(getenv func(string) string) float64 {
	if v := getenv("M3M0S_PROMPT_MIN_SCORE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
			return f
		}
	}
	return promptDefaultScore
}

type promptOutput struct {
	HookSpecificOutput struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

// RunPromptSearch is the per-prompt "read" side (D44): it searches memory by
// the text of the user's prompt and writes the hits above the relevance
// floor as additional context. Silent whenever nothing qualifies (short or
// slash-command prompt, no credentials, server down or slow, nothing
// relevant, everything already injected in this session).
func RunPromptSearch(ctx context.Context, payload Payload, deps Deps) {
	if deps.Getenv("M3M0S_PROMPT_INJECT") == "off" {
		return
	}
	prompt := strings.TrimSpace(payload.Prompt)
	if utf8.RuneCountInString(prompt) < promptMinChars || strings.HasPrefix(prompt, "/") {
		return
	}
	if r := []rune(prompt); len(r) > promptQueryMaxChars {
		prompt = string(r[:promptQueryMaxChars])
	}

	// D47: a prompt with no topic-bearing term ("pode fazer merge e deploy")
	// matches generic memories of any project; inject nothing for it, and for
	// the rest keep only hits that mention one of the terms.
	var terms []string
	if deps.Getenv("M3M0S_PROMPT_LEXICAL") != "off" {
		terms = specificTerms(prompt)
		if len(terms) == 0 {
			return
		}
	}

	baseURL, apiKey, ok := ResolveCredentials(deps.Getenv, deps.HomeDir)
	if !ok {
		return
	}
	c := deps.NewClient(baseURL, apiKey)

	ctx, cancel := context.WithTimeout(ctx, promptSearchTimeout)
	defer cancel()

	// Same layered scope as SessionStart (D34): global plus the session's
	// project; no project means global only.
	proj := deps.Getenv("M3M0S_INJECT_PROJECT")
	if proj == "" {
		proj = project.Resolve(deps.Getenv, deps.HomeDir, payload.Cwd)
	}
	scope := ""
	if proj == "" {
		scope = "global"
	}
	// Vector mode: only it yields a cosine score that can be thresholded;
	// the hybrid fusion score is rank-based and keyword-only hits get 0.
	resp, err := c.Search(ctx, apitypes.SearchRequest{
		Query:   prompt,
		Limit:   promptSearchLimit,
		Mode:    "vector",
		Project: proj,
		Scope:   scope,
		// D58: this is an automatic injection, not a deliberate lookup.
		Purpose: apitypes.PurposeInject,
	})
	if err != nil {
		_, _ = fmt.Fprintf(deps.Stderr, "m3m0s hook claude-code: prompt search failed: %v\n", err)
		return
	}

	floor := promptMinScore(deps.Getenv)
	// A memory of another code project must clear a higher floor: auth or
	// token talk in one repo should not drag in a different repo's notes.
	// Pinned non-code domains (e.g. Hermes) have no "own project" and keep
	// the plain floor.
	own := ""
	if deps.Domain != nil {
		own = deps.Domain(payload.Cwd).Domain
	}
	foreignFloor := floor
	if strings.HasPrefix(own, "code:") && deps.Getenv("M3M0S_PROMPT_FOREIGN_BOOST") != "off" {
		foreignFloor = floor + promptForeignBoost
	}
	seenPath, seen := loadSeen(deps.HomeDir, payload.SessionID)
	folded := foldText(prompt)
	var hits []schema.Entry
	for _, e := range InjectableEntries(resp.Results) {
		if e.Score == nil || *e.Score < floor || seen[e.ID] {
			continue
		}
		if e.Domain != own && strings.HasPrefix(e.Domain, "code:") && *e.Score < foreignFloor {
			// D56: a prompt that names the other project ("deploy of
			// project-a" asked from another repo) is a deliberate
			// cross-project read. The penalty exists to keep unrelated
			// auth/token talk from dragging in a different repo's notes,
			// not to block this.
			if !promptNamesProject(folded, e.Domain) {
				continue
			}
		}
		if terms != nil && !sharesTerm(e.Content, terms) {
			continue
		}
		hits = append(hits, e)
		if len(hits) == promptMaxInjected {
			break
		}
	}
	hits = apitypes.FitTokenBudget(hits, promptTokenBudget)
	if len(hits) == 0 {
		return
	}

	for _, e := range hits {
		seen[e.ID] = true
	}
	saveSeen(seenPath, seen)

	block := apitypes.BuildContextBlock(hits)
	var out promptOutput
	out.HookSpecificOutput.HookEventName = "UserPromptSubmit"
	out.HookSpecificOutput.AdditionalContext = block
	data, err := json.Marshal(out)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(deps.Stderr, "m3m0s hook claude-code: prompt search injected %d memories, ~%d tokens\n", len(hits), apitypes.EstimateTokens(block))
	_, _ = fmt.Fprintln(deps.Stdout, string(data))
}

// promptNamesProject reports whether the prompt mentions the memory's code
// project by name ("playheadtv" for code:playheadtv), accent-folded and
// case-insensitive. See D56.
func promptNamesProject(foldedPrompt, domain string) bool {
	name := strings.TrimPrefix(domain, "code:")
	if name == "" {
		return false
	}
	return strings.Contains(foldedPrompt, foldText(name))
}

// loadSeen returns the ids already injected by prompt search in this
// session, so the same memory is not repeated on every prompt. Any error
// degrades to "nothing seen yet".
func loadSeen(homeDir, sessionID string) (string, map[string]bool) {
	seen := map[string]bool{}
	if sessionID == "" {
		return "", seen
	}
	dir := filepath.Join(homeDir, ".m3m0s", "hooks", "claude-code")
	if os.MkdirAll(dir, 0o700) != nil {
		return "", seen
	}
	path := filepath.Join(dir, sessionID+".prompt-seen.json")
	if data, err := os.ReadFile(path); err == nil {
		var ids []string
		if json.Unmarshal(data, &ids) == nil {
			for _, id := range ids {
				seen[id] = true
			}
		}
	}
	return path, seen
}

func saveSeen(path string, seen map[string]bool) {
	if path == "" {
		return
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	if data, err := json.Marshal(ids); err == nil {
		_ = os.WriteFile(path, data, 0o600)
	}
}
