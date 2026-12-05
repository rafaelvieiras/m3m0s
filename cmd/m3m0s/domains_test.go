package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/client"
)

func domainsTestClient(t *testing.T, seen *[]string) *client.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/domains", func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, "GET "+r.URL.Path)
		writeJSONT(w, 200, apitypes.DomainsResponse{Domains: []apitypes.DomainSummary{
			{Domain: "code:pi-worktree-1-s0-0", Count: 41, SoftDeleted: 2},
			{Domain: "code:acme", Count: 900},
		}})
	})
	mux.HandleFunc("/api/v1/domains/remap", func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, "POST "+r.URL.Path+" "+r.URL.Query().Encode())
		var req apitypes.RemapDomainRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := apitypes.RemapDomainResponse{From: req.From, To: req.To, DryRun: req.DryRun, Matched: 41}
		if !req.DryRun {
			resp.Moved = 41
		}
		writeJSONT(w, 200, resp)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return client.New(srv.URL, "k")
}

func TestDomainsListPrintsTable(t *testing.T) {
	var seen []string
	c := domainsTestClient(t, &seen)
	var out, errOut bytes.Buffer
	if err := domainsMain(context.Background(), c, &out, &errOut, []string{"list"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"MEMORIES", "41", "900", "code:pi-worktree-1-s0-0", "code:acme"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

func TestDomainsRemapDryRunAndReal(t *testing.T) {
	var seen []string
	c := domainsTestClient(t, &seen)

	var out, errOut bytes.Buffer
	if err := domainsMain(context.Background(), c, &out, &errOut,
		[]string{"remap", "--from", "code:pi-worktree-1-s0-0", "--to", "code:acme", "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "would move") || !strings.Contains(out.String(), "nothing changed") {
		t.Errorf("dry run output: %s", out.String())
	}

	out.Reset()
	if err := domainsMain(context.Background(), c, &out, &errOut,
		[]string{"remap", "--from", "code:pi-worktree-1-s0-0", "--to", "code:acme"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "moved 41 of 41") {
		t.Errorf("remap output: %s", out.String())
	}
}

func TestDomainsRemapRequiresBothDomains(t *testing.T) {
	var seen []string
	c := domainsTestClient(t, &seen)
	var out, errOut bytes.Buffer
	err := domainsMain(context.Background(), c, &out, &errOut, []string{"remap", "--from", "code:a"})
	if err == nil || !strings.Contains(err.Error(), "--from and --to") {
		t.Fatalf("err = %v, want a usage error", err)
	}
}
