package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/auth"
	"github.com/rafaelvieiras/m3m0s/internal/jobs"
	"github.com/rafaelvieiras/m3m0s/internal/store"
)

// The domain inventory and the remap are operator tools (#54): they must be
// reachable against a remote instance (production) and behind auth, because a
// remap rewrites the scope of every entry in a domain.
func newDomainsServer(t *testing.T) (base, key string, memStore *store.MemoryStore) {
	t.Helper()
	memStore, err := store.New(t.TempDir(), "sk-domains-secret", oneHotEmbedServer(t).URL)
	if err != nil {
		t.Fatal(err)
	}
	keyStore, _ := auth.LoadStore(memStore.DB())
	rawKey, _, _ := keyStore.Create("test")
	sched := jobs.NewScheduler(time.Hour)
	srv := httptest.NewServer(New(memStore, keyStore, nil, nil, 0, sched, memStore.DB()).Handler())
	t.Cleanup(srv.Close)
	return srv.URL, rawKey, memStore
}

func TestDomainsEndpointsRequireAuth(t *testing.T) {
	base, _, _ := newDomainsServer(t)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/v1/domains", ""},
		{"POST", "/api/v1/domains/remap", `{"from":"code:a","to":"code:b"}`},
	} {
		if code, _ := doReq(t, base, "", tc.method, tc.path, tc.body); code != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s = %d, want 401", tc.method, tc.path, code)
		}
	}
}

func TestDomainsListAndRemapEndToEnd(t *testing.T) {
	base, key, memStore := newDomainsServer(t)
	ctx := context.Background()

	for _, in := range []store.AddInput{
		{Content: "the deploy pins the image digest", Domain: "code:wt-one"},
		{Content: "the release is cut by the release-please pull request", Domain: "code:acme"},
	} {
		if _, err := memStore.Add(ctx, in, time.Now()); err != nil {
			t.Fatalf("Add %q: %v", in.Content, err)
		}
	}

	code, body := doReq(t, base, key, "GET", "/api/v1/domains", "")
	if code != http.StatusOK {
		t.Fatalf("GET /domains = %d: %s", code, body)
	}
	var list apitypes.DomainsResponse
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	if len(list.Domains) != 2 {
		t.Fatalf("got %d domains, want 2: %s", len(list.Domains), body)
	}

	// Dry run first: it must report what would move without moving anything.
	code, body = doReq(t, base, key, "POST", "/api/v1/domains/remap",
		`{"from":"code:wt-one","to":"code:acme","dry_run":true}`)
	if code != http.StatusOK {
		t.Fatalf("dry run = %d: %s", code, body)
	}
	var res apitypes.RemapDomainResponse
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	if res.Matched != 1 || res.Moved != 0 {
		t.Fatalf("dry run matched=%d moved=%d, want 1/0", res.Matched, res.Moved)
	}

	code, body = doReq(t, base, key, "POST", "/api/v1/domains/remap", `{"from":"code:wt-one","to":"code:acme"}`)
	if code != http.StatusOK {
		t.Fatalf("remap = %d: %s", code, body)
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	if res.Matched != 1 || res.Moved != 1 {
		t.Fatalf("remap matched=%d moved=%d, want 1/1", res.Matched, res.Moved)
	}

	// Invalid input is a 400 with the reason, not a 500.
	for _, bad := range []string{
		`{"from":"code:a"}`,
		`{"from":"code:same","to":"code:same"}`,
		`{"from":"not a domain","to":"code:b"}`,
		`{}`,
	} {
		if code, body := doReq(t, base, key, "POST", "/api/v1/domains/remap", bad); code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400: %s", bad, code, body)
		}
	}
}
