package store

import (
	"context"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/schema"
)

// markRawNoFacts turns an entry into the D42 raw fallback: extraction ran and
// found nothing durable, so the chunk was kept as-is and tagged. Nothing else
// in the pipeline looks at the tag today, which is what #122 is about.
func markRawNoFacts(t *testing.T, s *MemoryStore, id string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.index[id]
	if e.Metadata == nil {
		e.Metadata = map[string]string{}
	}
	e.Metadata[metadataKeyExtraction] = metadataExtractionNoFacts
	if err := s.db.UpdateMetadata(context.Background(), id, e.Metadata, e.UpdatedAt); err != nil {
		t.Fatalf("UpdateMetadata: %v", err)
	}
	s.index[id] = e
}

// addTestFact stores one entry with no extractor configured (a single raw
// entry) and returns its ID.
func addTestFact(t *testing.T, s *MemoryStore, content, domain string) string {
	t.Helper()
	out, err := s.Add(context.Background(), AddInput{Content: content, Domain: domain}, time.Now())
	if err != nil {
		t.Fatalf("Add(%q): %v", content, err)
	}
	if len(out.Entries) != 1 {
		t.Fatalf("Add(%q) stored %d entries, want 1", content, len(out.Entries))
	}
	return out.Entries[0].Entry.ID
}

func hasID(entries []schema.Entry, id string) bool {
	for _, e := range entries {
		if e.ID == id {
			return true
		}
	}
	return false
}

// #122: an injection never gets an entry the extractor itself rejected as
// carrying no durable fact.
func TestSearchInjectionSkipsRawEntries(t *testing.T) {
	s := newTestStore(t)
	rawID := addTestFact(t, s, "deploy runbook for the stack: the digests live in the compose file", "code:m3m0s")
	markRawNoFacts(t, s, rawID)

	got, err := s.Search(context.Background(), "deploy runbook digest compose", 5, Filter{Inject: true, ExcludeRaw: true}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if hasID(got, rawID) {
		t.Fatalf("injection returned the raw entry %s: %v", rawID, ids(got))
	}
}

// The same entry stays reachable on a deliberate lookup: the raw text is the
// only evidence of whatever the capture saw, so hiding it from search would
// make bugs like it unreachable.
func TestSearchKeepsRawEntriesWithoutExcludeRaw(t *testing.T) {
	s := newTestStore(t)
	rawID := addTestFact(t, s, "scraped panel marker with no durable fact inside it", "code:m3m0s")
	markRawNoFacts(t, s, rawID)

	got, err := s.Search(context.Background(), "scraped panel marker durable fact", 5, Filter{}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if !hasID(got, rawID) {
		t.Fatalf("plain search dropped the raw entry %s: %v", rawID, ids(got))
	}
}

// The session digest reads /recent with purpose=inject, so the same rule has
// to hold there.
func TestRecentInjectionSkipsRawEntries(t *testing.T) {
	s := newTestStore(t)
	rawID := addTestFact(t, s, "raw digest candidate that carries no fact", "code:m3m0s")
	markRawNoFacts(t, s, rawID)

	got := s.Recent(10, Filter{Inject: true, ExcludeRaw: true}, time.Now())
	if hasID(got, rawID) {
		t.Fatalf("injection recent returned the raw entry %s: %v", rawID, ids(got))
	}
	if kept := s.Recent(10, Filter{}, time.Now()); !hasID(kept, rawID) {
		t.Fatalf("plain recent dropped the raw entry %s: %v", rawID, ids(kept))
	}
}

// A caller reading the API has to be able to tell a raw fallback from an
// extracted fact without knowing the metadata key.
func TestEntriesFlagRawFallbacks(t *testing.T) {
	s := newTestStore(t)
	rawID := addTestFact(t, s, "raw text kept for audit", "code:m3m0s")
	markRawNoFacts(t, s, rawID)
	okID := addTestFact(t, s, "the release flow is PR then tag", "code:m3m0s")

	got, err := s.Search(context.Background(), "release flow tag raw text audit", 10, Filter{}, time.Now())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	for _, e := range got {
		switch e.ID {
		case rawID:
			if !e.Raw {
				t.Errorf("raw entry %s not flagged as raw", rawID)
			}
		case okID:
			if e.Raw {
				t.Errorf("extracted entry %s wrongly flagged as raw", okID)
			}
		}
	}
}
