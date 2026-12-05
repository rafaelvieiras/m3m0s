package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
)

// The raw-fallback backlog (#65, item 3) must be visible from Insights: how
// many entries are waiting for a repair, how many are settled for good (D42),
// and what the last run of the retroactive job did. Without these numbers a
// burst of failed extractions is invisible — the entries simply stop being
// facts and nothing reports it.

func setExtractionTag(t *testing.T, s *MemoryStore, id, tag string) {
	t.Helper()
	md := map[string]string{apitypes.MetadataKeyExtraction: tag}
	if _, err := s.Update(context.Background(), id, UpdatePatch{Metadata: &md}, time.Now()); err != nil {
		t.Fatalf("Update metadata of %s: %v", id, err)
	}
}

func addRawEntry(t *testing.T, s *MemoryStore, domain, content string) string {
	t.Helper()
	out, err := s.Add(context.Background(), AddInput{Content: content, Domain: domain}, time.Now())
	if err != nil {
		t.Fatalf("Add %q: %v", content, err)
	}
	return out.Entries[0].Entry.ID
}

// errExtractionDown stands for any provider failure (timeout, 5xx): the job
// must count it and keep the entry as a candidate.
var errExtractionDown = errors.New("extraction provider timed out")

func TestInsightsRawRepairSeparatesRepairableFromSettled(t *testing.T) {
	s := newTestStore(t)

	// Separate domains: the fake embedder returns near-identical vectors, and
	// dedup (same domain) would merge the two entries into one.
	fallback := addRawEntry(t, s, "code:m3m0s", "deploy the container by digest, never by the latest tag")
	setExtractionTag(t, s, fallback, metadataExtractionRawFallback)
	settled := addRawEntry(t, s, "code:other", "bananas turn yellow because of ethylene gas")
	setExtractionTag(t, s, settled, metadataExtractionNoFacts)

	rr := s.InsightsOverview(time.Now()).RawRepair

	if rr.Pending != 1 {
		t.Fatalf("pending = %d, want 1 (only the raw fallback is repairable)", rr.Pending)
	}
	if rr.RawFallback != 1 {
		t.Fatalf("raw_fallback = %d, want 1", rr.RawFallback)
	}
	if rr.NoDurableFacts != 1 {
		t.Fatalf("no_durable_facts = %d, want 1", rr.NoDurableFacts)
	}
	if rr.LastRunAt != nil {
		t.Fatalf("last_run_at = %v before any run, want empty", rr.LastRunAt)
	}
}

func TestInsightsRawRepairRecordsTheLastRun(t *testing.T) {
	s := newTestStore(t)
	addRawEntry(t, s, "code:m3m0s", "Alice prefers Docker for deployment and uses Go in the core.")

	s.SetExtractor(funcExtractor{fn: func(context.Context, string, string) ([]string, error) {
		return nil, errExtractionDown
	}})

	if _, err := s.RunRetroactiveExtraction(context.Background()); err != nil {
		t.Fatalf("RunRetroactiveExtraction: %v", err)
	}
	rr := s.InsightsOverview(time.Now()).RawRepair
	if rr.LastRunAt == nil {
		t.Fatal("last_run_at is empty after a run")
	}
	if rr.LastProcessed != 0 || rr.LastFailed != 1 {
		t.Fatalf("last run: processed=%d failed=%d, want 0/1", rr.LastProcessed, rr.LastFailed)
	}
	if rr.Pending != 1 {
		t.Fatalf("pending = %d after a failed run, want 1 (the entry stays a candidate)", rr.Pending)
	}

	s.SetExtractor(funcExtractor{fn: func(context.Context, string, string) ([]string, error) {
		return []string{"Alice prefers Docker for deployment."}, nil
	}})
	processed, err := s.RunRetroactiveExtraction(context.Background())
	if err != nil {
		t.Fatalf("RunRetroactiveExtraction (2nd): %v", err)
	}
	if processed != 1 {
		t.Fatalf("processed = %d, want 1", processed)
	}
	rr = s.InsightsOverview(time.Now()).RawRepair
	if rr.LastProcessed != 1 || rr.LastFailed != 0 {
		t.Fatalf("last run: processed=%d failed=%d, want 1/0", rr.LastProcessed, rr.LastFailed)
	}
	if rr.Pending != 0 {
		t.Fatalf("pending = %d after a successful repair, want 0", rr.Pending)
	}
}

// A raw fallback that later goes through the retroactive job must produce
// facts WITHOUT the fallback tag. The job copies the snapshot's metadata into
// every new fact, so the tag used to survive: 98 healthy extracted facts in
// production were counted as "raw fallback" forever, and Insights reported a
// backlog that did not exist (#65).
func TestRetroExtractionDoesNotInheritTheFallbackTag(t *testing.T) {
	s := newTestStore(t)
	id := addRawEntry(t, s, "code:m3m0s", "deploy the container by digest, never by the latest image tag")
	setExtractionTag(t, s, id, metadataExtractionRawFallback)

	s.SetExtractor(&fakeExtractor{facts: []string{"the container is deployed by digest, never by the latest tag"}})
	t.Cleanup(func() { s.SetExtractor(nil) })

	processed, err := s.RunRetroactiveExtraction(context.Background())
	if err != nil {
		t.Fatalf("RunRetroactiveExtraction: %v", err)
	}
	if processed != 1 {
		t.Fatalf("processed = %d, want 1", processed)
	}

	s.mu.RLock()
	var facts []string
	for _, e := range s.index {
		if e.ID == id {
			continue
		}
		facts = append(facts, e.ID)
		if tag, has := e.Metadata[metadataKeyExtraction]; has {
			t.Errorf("extracted fact %s inherited extraction=%q", e.ID, tag)
		}
		if _, has := e.Metadata[metadataKeySourceContentRef]; !has {
			t.Errorf("extracted fact %s has no source_content_ref", e.ID)
		}
	}
	s.mu.RUnlock()
	if len(facts) != 1 {
		t.Fatalf("fatos extraidos = %d, want 1", len(facts))
	}

	if rr := s.InsightsOverview(time.Now()).RawRepair; rr.RawFallback != 0 || rr.Pending != 0 {
		t.Fatalf("raw_repair = %+v, want a clean backlog after the repair", rr)
	}
}
