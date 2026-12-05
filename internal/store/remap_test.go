package store

import (
	"context"
	"testing"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
)

// Historical worktree entries cannot be re-attributed by a pure rule: the
// instance directory is named after a uuid and nothing else in the row says
// which project it was (#54). RemapDomain is the explicit, reversible-by-id
// way to consolidate them: move the entries, keep the old domain as
// metadata.origin_domain, never lose content and never re-embed.

func TestRemapDomainMovesEntriesAndKeepsOrigin(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	// Two entries in the same phantom domain. They are added in separate
	// domains and then moved with Update: the fake embedder is deterministic
	// but its vectors are close enough that two Adds in one domain would be
	// deduplicated, and this test is about the remap, not about dedup.
	const wtDomain = "code:pi-worktree-52f2bd17-s0-0"
	wt := addRawEntry(t, s, "code:wt-one", "the build fails when the temp dir is on ramdisk")
	other := addRawEntry(t, s, "code:wt-two", "always run gofmt before the commit hook")
	keep := addRawEntry(t, s, "code:acme", "the release is cut by the release-please pull request")
	for _, id := range []string{wt, other} {
		d := wtDomain
		if _, err := s.Update(ctx, id, UpdatePatch{Domain: &d}, time.Now()); err != nil {
			t.Fatalf("Update domain of %s: %v", id, err)
		}
	}

	now := time.Now()
	dry, err := s.RemapDomain(ctx, wtDomain, "code:acme", true, now)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if dry.Matched != 2 || dry.Moved != 0 {
		t.Fatalf("dry run matched=%d moved=%d, want 2/0", dry.Matched, dry.Moved)
	}
	if got, err := s.Get(wt, now); err != nil || got.Domain != wtDomain {
		t.Fatalf("dry run changed the entry: domain=%q err=%v", got.Domain, err)
	}

	res, err := s.RemapDomain(ctx, wtDomain, "code:acme", false, now)
	if err != nil {
		t.Fatalf("remap: %v", err)
	}
	if res.Matched != 2 || res.Moved != 2 {
		t.Fatalf("matched=%d moved=%d, want 2/2", res.Matched, res.Moved)
	}

	for _, id := range []string{wt, other} {
		got, err := s.Get(id, now)
		if err != nil {
			t.Fatalf("Get %s: %v", id, err)
		}
		if got.Domain != "code:acme" {
			t.Errorf("%s domain = %q, want code:acme", id, got.Domain)
		}
		if got.DomainCategory != "code" {
			t.Errorf("%s category = %q, want code", id, got.DomainCategory)
		}
		if got.Metadata[apitypes.MetadataKeyOriginDomain] != wtDomain {
			t.Errorf("%s origin_domain = %q, want the worktree domain", id, got.Metadata[apitypes.MetadataKeyOriginDomain])
		}
	}

	// The untouched entry keeps no origin: it never moved.
	if got, err := s.Get(keep, now); err != nil {
		t.Fatalf("Get: %v", err)
	} else if _, has := got.Metadata[apitypes.MetadataKeyOriginDomain]; has {
		t.Error("an entry that did not move gained origin_domain")
	}

	// The vector index follows the move, so a scoped dedup/search finds them.
	hits, err := s.Search(ctx, "gofmt before the commit", 10, Filter{Domain: "code:acme"}, now)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	found := false
	for _, r := range hits {
		if r.ID == other {
			found = true
		}
	}
	if !found {
		t.Errorf("the moved entry is not found in a search scoped to code:acme")
	}
}

func TestRemapDomainKeepsTheFirstOrigin(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id := addRawEntry(t, s, "code:pi-worktree-a-s0-0", "the cache key must include the embedding model")
	if _, err := s.Update(ctx, id, UpdatePatch{Metadata: &map[string]string{
		apitypes.MetadataKeyOriginDomain: "code:pi-worktree-original-s0-0",
	}}, time.Now()); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, err := s.RemapDomain(ctx, "code:pi-worktree-a-s0-0", "code:acme", false, time.Now()); err != nil {
		t.Fatalf("remap: %v", err)
	}
	got, err := s.Get(id, time.Now())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Metadata[apitypes.MetadataKeyOriginDomain] != "code:pi-worktree-original-s0-0" {
		t.Errorf("origin_domain = %q, want the first origin kept", got.Metadata[apitypes.MetadataKeyOriginDomain])
	}
}

func TestRemapDomainRejectsInvalidInput(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, err := s.RemapDomain(ctx, "code:same", "code:same", false, time.Now()); err == nil {
		t.Error("remapping a domain to itself must fail")
	}
	if _, err := s.RemapDomain(ctx, "not a domain", "code:x", false, time.Now()); err == nil {
		t.Error("an invalid source domain must fail")
	}
	if _, err := s.RemapDomain(ctx, "code:x", "code:two words", false, time.Now()); err == nil {
		t.Error("an invalid target domain must fail")
	}
	res, err := s.RemapDomain(ctx, "code:absent", "code:x", false, time.Now())
	if err != nil || res.Matched != 0 {
		t.Errorf("remapping an absent domain: res=%+v err=%v, want 0 and no error", res, err)
	}
}
