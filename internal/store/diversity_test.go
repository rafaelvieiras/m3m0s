package store

import (
	"context"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/schema"
)

// vec builds a sparse 8-dim vector (the dim of the test fakes) dominated by
// axis n, with a small tilt towards the next axis. Two vectors on the same
// axis are the same direction (cosine ~1); on different axes they are
// orthogonal, which also keeps the entries out of the "related" band that
// would link them at write time and bring one back as a 1-hop expansion.
func vec(n int, tilt float32) []float32 {
	v := make([]float32, 8)
	v[n] = 1
	v[(n+1)%8] = tilt
	return v
}

// newTestStoreWithVectors is newTestStore with a fake embeddings server that
// returns a fixed vector per input text, which is the only way to pin the
// cosine between two entries.
func newTestStoreWithVectors(t *testing.T, vectors map[string][]float32) *MemoryStore {
	t.Helper()
	srv := vectorEmbedServer(t, vectors)
	s, err := New(t.TempDir(), "fake-key", srv.URL)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

const (
	gateA  = "the quality gate blocks above 0.47 percent"
	gateB  = "O portao de qualidade bloqueia acima de 0,47 por cento"
	gateC  = "quality gate: 0.47 percent blocks the deploy"
	other  = "the publish job runs at noon UTC"
	other2 = "the backup lives on the nas share"
	other3 = "the deploy script tags the release branch"
)

// nearDupVectors puts the three gate variants on almost the same direction
// (cosine ~0.9999 between them) and the unrelated fact far away from both.
// The variants carry different domains: within one domain the write path
// would merge anything above DedupSimilarityThreshold (0.95) before it could
// ever reach the read path — which is precisely why the real duplicates that
// survive are the cross-language, cross-domain ones (#123).
func nearDupVectors() map[string][]float32 {
	return map[string][]float32{
		"quality gate threshold": vec(0, 0.02),
		gateA:                    vec(0, 0.020),
		gateB:                    vec(0, 0.021),
		gateC:                    vec(0, 0.019),
		other:                    vec(1, 0.02),
		other2:                   vec(2, 0.02),
		other3:                   vec(3, 0.02),
	}
}

// #123: an injection never spends more than one slot on the same fact.
func TestSearchDiversitySkipsNearDuplicates(t *testing.T) {
	s := newTestStoreWithVectors(t, nearDupVectors())
	addTestFact(t, s, gateA, "code:alpha")
	addTestFact(t, s, gateB, "code:beta")
	addTestFact(t, s, gateC, "code:gamma")
	addTestFact(t, s, other, "code:alpha")
	addTestFact(t, s, other2, "code:beta")
	addTestFact(t, s, other3, "code:gamma")

	got, err := s.Search(context.Background(), "quality gate threshold", 3, Filter{Inject: true, Diversity: DiversityThreshold}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3 (a skip must not shrink the block when the pool has room): %v", len(got), contentsOf(got))
	}
	if n := countGate(got); n > 1 {
		t.Fatalf("block carried %d variants of the same fact: %v", n, contentsOf(got))
	}
	if got[0].Content != gateA {
		t.Fatalf("first hit = %q, want the best-scoring one (%q): %v", got[0].Content, gateA, contentsOf(got))
	}
}

// Diversity off keeps the old behaviour, which is what every caller that is
// not an injection gets.
func TestSearchDiversityOffKeepsNearDuplicates(t *testing.T) {
	s := newTestStoreWithVectors(t, nearDupVectors())
	addTestFact(t, s, gateA, "code:alpha")
	addTestFact(t, s, gateB, "code:beta")
	addTestFact(t, s, other, "code:alpha")

	got, err := s.Search(context.Background(), "quality gate threshold", 2, Filter{Inject: true}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if n := countGate(got); n != 2 {
		t.Fatalf("diversity off must keep both variants, got %d: %v", n, contentsOf(got))
	}
}

// When every candidate left is a near-duplicate, the block falls back to the
// plain top-N: fewer memories than the caller asked for is never better than
// a repeated one.
func TestSearchDiversityFallsBackWhenPoolIsAllNearDuplicates(t *testing.T) {
	s := newTestStoreWithVectors(t, nearDupVectors())
	addTestFact(t, s, gateA, "code:alpha")
	addTestFact(t, s, gateB, "code:beta")

	got, err := s.Search(context.Background(), "quality gate threshold", 2, Filter{Inject: true, Diversity: DiversityThreshold}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2 (fallback to the plain top-N): %v", len(got), contentsOf(got))
	}
}

// The session digest reads /recent, so the same rule has to hold there.
func TestRecentDiversitySkipsNearDuplicates(t *testing.T) {
	s := newTestStoreWithVectors(t, nearDupVectors())
	addTestFact(t, s, gateA, "code:alpha")
	addTestFact(t, s, gateB, "code:beta")
	addTestFact(t, s, other, "code:alpha")

	got := s.Recent(3, Filter{Inject: true, Diversity: DiversityThreshold}, time.Now())
	if len(got) != 3 {
		t.Fatalf("recent = %d entries, want 3 (fallback keeps the count): %v", len(got), contentsOf(got))
	}
	if n := countGate(got[:2]); n > 1 {
		t.Fatalf("the first two entries of the digest are the same fact: %v", contentsOf(got))
	}
	if n := countGate(s.Recent(3, Filter{}, time.Now())); n != 2 {
		t.Fatalf("plain recent must keep both variants, got %d", n)
	}
}

func countGate(entries []schema.Entry) int {
	n := 0
	for _, e := range entries {
		if e.Content == gateA || e.Content == gateB || e.Content == gateC {
			n++
		}
	}
	return n
}

// The selection keeps the first candidate of each cluster and refills from
// the rest of the pool, in order.
func TestSelectDiverseKeepsFirstOfEachCluster(t *testing.T) {
	scores := []candidateScore{
		{entry: schema.Entry{ID: "a1"}, similarity: 0.9, vec: vec(0, 0.02)},
		{entry: schema.Entry{ID: "a2"}, similarity: 0.89, vec: vec(0, 0.021)},
		{entry: schema.Entry{ID: "b1"}, similarity: 0.7, vec: vec(1, 0.02)},
		{entry: schema.Entry{ID: "a3"}, similarity: 0.6, vec: vec(0, 0.019)},
		{entry: schema.Entry{ID: "c1"}, similarity: 0.5, vec: vec(2, 0.02)},
	}
	got := selectDiverse(scores, 3, DiversityThreshold)
	if want := []string{"a1", "b1", "c1"}; !sameIDs(got, want) {
		t.Fatalf("selectDiverse = %v, want %v", candidateIDs(got), want)
	}
	// limit 5 with only 3 distinct directions fills the remaining slots in
	// ranking order.
	if got := selectDiverse(scores, 5, DiversityThreshold); len(got) != 5 {
		t.Fatalf("selectDiverse limit 5 returned %d entries, want 5", len(got))
	}
	// A threshold of 0 disables the pass entirely.
	if got := selectDiverse(scores, 3, 0); !sameIDs(got, []string{"a1", "a2", "b1"}) {
		t.Fatalf("threshold 0 changed the order: %v", candidateIDs(got))
	}
}

func candidateIDs(in []candidateScore) []string {
	out := make([]string, len(in))
	for i, c := range in {
		out[i] = c.entry.ID
	}
	return out
}

func sameIDs(in []candidateScore, want []string) bool {
	got := candidateIDs(in)
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func contentsOf(entries []schema.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Content
	}
	return out
}

// The 1-hop expansion (D15) is skipped by the diversity pass but not by the
// raw exclusion: a raw fallback linked to a real fact must not sneak into the
// block through related_to.
func TestInjectionExpansionSkipsRawEntries(t *testing.T) {
	s := newTestStore(t)
	okID := addTestFact(t, s, "the deploy notes of this stack", "code:m3m0s")
	// Another domain: the test embedding fake returns near-identical vectors
	// for any text, so a second entry in the same domain would be merged by
	// dedup instead of existing side by side.
	rawID := addTestFact(t, s, "raw scraped chunk about the deploy", "code:other")
	markRawNoFacts(t, s, rawID)

	md := map[string]string{metadataKeyRelatedTo: rawID}
	if _, err := s.Update(context.Background(), okID, UpdatePatch{Metadata: &md}, time.Now()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := s.Search(context.Background(), "deploy notes stack", 5, Filter{Inject: true, ExcludeRaw: true}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if hasID(got, rawID) {
		t.Fatalf("raw entry came back through the related expansion: %v", ids(got))
	}
}
