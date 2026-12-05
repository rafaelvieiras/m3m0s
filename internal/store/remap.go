package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/schema"
)

// Domain remap (#54, D63).
//
// A domain is derived from the working directory. When that derivation was
// wrong (a worktree instance named after a uuid, a subagent directory), the
// entries already stored under it cannot be re-attributed by a rule: the row
// holds nothing but the wrong name. RemapDomain is the explicit, operator-
// driven way to consolidate them: it moves the entries to the domain they
// belong to, keeps the old name in metadata.origin_domain for provenance, and
// never touches content, embedding or created_at — so a remap of thousands of
// memories costs no embedding call and loses no history.
//
// It is deliberately not automatic: guessing the project from the content
// would be a silent rewrite of the user's memory.

// RemapDomain moves every entry of the from domain to the to domain.
//
// The old domain is preserved in metadata.origin_domain of each moved entry,
// unless the entry already carries one (the first origin wins: a second move
// must not overwrite where the memory really came from). Soft-deleted entries
// move too — they are restored by the same rules, and leaving them behind
// would recreate the phantom domain on the first restore.
func (s *MemoryStore) RemapDomain(ctx context.Context, from, to string, dryRun bool, now time.Time) (apitypes.RemapDomainResponse, error) {
	from = schema.CanonicalDomain(strings.TrimSpace(from))
	to = schema.CanonicalDomain(strings.TrimSpace(to))
	if err := schema.ValidateDomain(from); err != nil {
		return apitypes.RemapDomainResponse{}, &ValidationError{Code: "invalid_domain", Message: "from: " + err.Error()}
	}
	if err := schema.ValidateDomain(to); err != nil {
		return apitypes.RemapDomainResponse{}, &ValidationError{Code: "invalid_domain", Message: "to: " + err.Error()}
	}
	if from == to {
		return apitypes.RemapDomainResponse{}, &ValidationError{Code: "same_domain", Message: "from and to are the same domain"}
	}

	ids := make([]string, 0, 64)
	s.mu.RLock()
	for id, e := range s.index {
		if e.Domain == from {
			ids = append(ids, id)
		}
	}
	s.mu.RUnlock()
	sort.Strings(ids) // deterministic order: the same dry run reports the same list

	res := apitypes.RemapDomainResponse{From: from, To: to, DryRun: dryRun, Matched: len(ids)}
	if dryRun || len(ids) == 0 {
		return res, nil
	}

	category := schema.DomainCategory(to)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return res, fmt.Errorf("remap domain: %w", err)
		}
		s.mu.RLock()
		entry, ok := s.index[id]
		s.mu.RUnlock()
		if !ok || entry.Domain != from {
			continue // deleted or moved in the meantime
		}

		md := entry.Metadata
		if md == nil {
			md = map[string]string{}
		}
		if _, has := md[apitypes.MetadataKeyOriginDomain]; !has {
			md = withMetadata(md, apitypes.MetadataKeyOriginDomain, from)
		}

		internalMD, err := s.internalizeMetadata(ctx, md)
		if err != nil {
			return res, fmt.Errorf("remap %s: %w", id, err)
		}
		if err := s.db.UpdateDomain(ctx, id, to, category, internalMD, now); err != nil {
			return res, err
		}

		entry.Domain = to
		entry.DomainCategory = category
		entry.Metadata = internalMD
		entry.UpdatedAt = now
		s.vecs.setDomain(id, to)
		s.mu.Lock()
		s.index[id] = entry
		s.mu.Unlock()
		res.Moved++
	}
	return res, nil
}

// Domains lists every domain with its active-entry count, oldest and newest
// entry, and how many soft-deleted entries still belong to it.
func (s *MemoryStore) Domains() []apitypes.DomainSummary {
	byDomain := map[string]*apitypes.DomainSummary{}
	s.mu.RLock()
	for _, e := range s.index {
		d := byDomain[e.Domain]
		if d == nil {
			d = &apitypes.DomainSummary{Domain: e.Domain}
			byDomain[e.Domain] = d
		}
		if isSoftDeleted(e) {
			d.SoftDeleted++
			continue
		}
		d.Count++
		created := e.CreatedAt.UTC()
		if d.Oldest == nil || created.Before(*d.Oldest) {
			oldest := created
			d.Oldest = &oldest
		}
		if d.Newest == nil || created.After(*d.Newest) {
			newest := created
			d.Newest = &newest
		}
	}
	s.mu.RUnlock()

	out := make([]apitypes.DomainSummary, 0, len(byDomain))
	for _, d := range byDomain {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Domain < out[j].Domain
	})
	return out
}
