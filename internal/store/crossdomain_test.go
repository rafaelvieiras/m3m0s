package store

import (
	"context"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
)

// Cross-domain duplicates (#54, item 2) and the number guard (item 4).
//
// Dedup only compares entries of the same domain at 0.95 cosine. The same fact
// captured in two projects is never compared, so it lives twice; and two facts
// that differ only in a number ("134 insertions" vs "172 insertions") are close
// enough in the vector space to be merged into one, silently losing one of
// them. The first must be *flagged* for a human (never merged automatically);
// the second must never merge at all.

func addFact(t *testing.T, s *MemoryStore, domain, content string) string {
	t.Helper()
	out, err := s.Add(context.Background(), AddInput{Content: content, Domain: domain}, time.Now())
	if err != nil {
		t.Fatalf("Add %q in %s: %v", content, domain, err)
	}
	return out.Entries[0].Entry.ID
}

func TestAddFlagsTheSameFactInAnotherDomain(t *testing.T) {
	s := newTestStore(t)

	first := addFact(t, s, "code:alpha", "the deploy pins the image by digest, never by latest")
	second := addFact(t, s, "code:beta", "the deploy pins the image by digest, never by latest")

	if first == second {
		t.Fatalf("the two adds share the id %s: a cross-domain duplicate must not merge", first)
	}
	got, err := s.Get(second, time.Now())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Domain != "code:beta" {
		t.Errorf("domain = %q, want code:beta (the entry must stay where it was written)", got.Domain)
	}
	if cand := got.Metadata[apitypes.MetadataKeyDuplicateOfCandidate]; cand != first {
		t.Errorf("metadata.duplicate_of_candidate = %q, want %q", cand, first)
	}
	// The original is untouched: flagging never rewrites the other side.
	orig, err := s.Get(first, time.Now())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if _, has := orig.Metadata[apitypes.MetadataKeyDuplicateOfCandidate]; has {
		t.Error("the first entry was flagged; only the new one carries the candidate")
	}
}

func TestAddDoesNotMergeOrFlagWhenTheNumbersDiffer(t *testing.T) {
	s := newTestStore(t)

	// Same domain: the two texts are near-identical for the embedder, so without
	// the guard they would collapse into one memory and the 172 would be lost.
	a := addFact(t, s, "code:alpha", "the loader gained 134 insertions in the last run")
	b := addFact(t, s, "code:alpha", "the loader gained 172 insertions in the last run")
	if a == b {
		t.Fatalf("two facts with different numbers were merged into %s", a)
	}
	if got, _ := s.Get(b, time.Now()); got.Metadata[apitypes.MetadataKeyDuplicateOfCandidate] != "" {
		t.Errorf("a same-domain pair was flagged for cross-domain review: %q", got.Metadata[apitypes.MetadataKeyDuplicateOfCandidate])
	}

	// Different domains: close enough to be flagged, but the numbers disagree, so
	// it is not the same fact.
	c := addFact(t, s, "code:beta", "the bundle now ships 134 files")
	d := addFact(t, s, "code:beta", "the bundle now ships 172 files")
	if c == d {
		t.Fatalf("different numbers in the same domain were merged into %s", c)
	}
}

func TestNumberConflict(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"the loader gained 134 insertions", "the loader gained 172 insertions", true},
		{"pinned at sha256:abc123def456", "pinned at sha256:999888777666", true},
		{"the build takes 30 seconds", "the build takes 30 seconds", false},
		{"no numbers here at all", "no numbers here at all", false},
		{"port 8080 is the default", "port 8080 is the default, 8443 for TLS", true},
		{"uses go 1.23", "uses go 1.24", true},
		{"v0.9.0 shipped", "v0.10.0 shipped", true},
	}
	for _, tc := range cases {
		if got := numbersConflict(tc.a, tc.b); got != tc.want {
			t.Errorf("numbersConflict(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
