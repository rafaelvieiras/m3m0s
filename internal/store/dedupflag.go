package store

import (
	"context"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rafaelvieiras/m3m0s/internal/apitypes"
	"github.com/rafaelvieiras/m3m0s/internal/schema"
)

// Cross-domain duplicate flagging and the number guard (#54, items 2 and 4).
//
// Dedup merges only inside the same domain, above DedupSimilarityThreshold. Two
// consequences measured on a real memory: the same fact captured in two
// projects lives twice, compared by nobody (436 pairs at >= 0.95 cosine across
// domains); and two facts that differ only in a number sit at 0.92-0.95 and look
// like a paraphrase, so a merge would silently pick one and drop the other.
//
// The flag is deliberately a flag: a cross-domain duplicate may be a fact that
// belongs to both projects (fine) or a global rule that was captured twice, and
// only a human can decide which. Nothing is merged and nothing is deleted.

// DedupFlagSimilarityThreshold is the cosine floor for flagging a duplicate in
// another domain. Lower than DedupSimilarityThreshold so the pair is caught
// while it is still visible, high enough that unrelated facts do not meet it.
const DedupFlagSimilarityThreshold = 0.93

// EnvDedupFlagThreshold overrides DedupFlagSimilarityThreshold per instance
// ("off" or "0" disables the flag).
const EnvDedupFlagThreshold = "M3M0S_DEDUP_FLAG_THRESHOLD"

// flagThreshold returns the cross-domain flag floor; <= 0 means off.
func flagThreshold() float64 {
	if v := strings.TrimSpace(os.Getenv(EnvDedupFlagThreshold)); v != "" {
		switch strings.ToLower(v) {
		case "off", "false", "disabled":
			return 0
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return DedupFlagSimilarityThreshold
}

// numberToken matches a number that carries meaning in a fact: plain integers
// and decimals, with an optional version-ish prefix or suffix (v1.23, 30s, 12%,
// #42). Digits glued to a word ("sha256", "utf8") are technical names, not
// quantities, and are ignored — otherwise every mention of sha256 would count
// as a number.
var numberToken = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])(v?\d+(?:\.\d+)*)(?:[^\p{L}\p{N}_]|$)`)

// hexToken matches a long hexadecimal run (a commit, a hash, a digest): two
// facts that carry different hashes are about different objects.
var hexToken = regexp.MustCompile(`\b[0-9a-f]{12,}\b`)

// numbersConflict reports whether the two texts carry different quantities or
// identifiers. When both sides have them and the sets differ, the two facts are
// not paraphrases of each other: merging one into the other loses information.
// A text with no numbers never conflicts (there is nothing to compare).
func numbersConflict(a, b string) bool {
	an, bn := extractTokens(a), extractTokens(b)
	if len(an) == 0 || len(bn) == 0 {
		return false
	}
	return !equalTokenSets(an, bn)
}

func extractTokens(text string) []string {
	seen := map[string]bool{}
	for _, m := range numberToken.FindAllStringSubmatch(text, -1) {
		seen[m[1]] = true
	}
	for _, m := range hexToken.FindAllString(text, -1) {
		// A hash is already covered by numberToken when it starts with digits;
		// keep the full value so "abc123def456" never matches "999888777666".
		seen[m] = true
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func equalTokenSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// crossDomainCandidate returns the closest entry of ANOTHER domain to the
// vector, or nil. Only entries that could be a real duplicate are considered:
// soft-deleted, expired and raw fallbacks are skipped (a raw chunk is not a
// fact worth pointing at).
func (s *MemoryStore) crossDomainCandidate(ctx context.Context, vec []float32, domain, project string, now time.Time) (*schema.Entry, float64, error) {
	if vec == nil {
		return nil, 0, nil
	}
	scores, err := s.collectCandidates(ctx, "", "", vec, 1, ModeVector, func(e schema.Entry) bool {
		return e.Domain != domain && e.ProjectValue() == project && !isSoftDeleted(e) && !isExpired(e, now) && !isRawNoFacts(e)
	})
	if err != nil {
		return nil, 0, err
	}
	if len(scores) == 0 {
		return nil, 0, nil
	}
	return &scores[0].entry, scores[0].similarity, nil
}

// flagCrossDomainDuplicate marks entry with the candidate it duplicates. It
// never merges, never touches the candidate and never overwrites an existing
// flag (the first candidate found stays as the reference).
func (s *MemoryStore) flagCrossDomainDuplicate(ctx context.Context, entry *schema.Entry, candidate *schema.Entry, similarity float64, now time.Time) error {
	if entry == nil || candidate == nil {
		return nil
	}
	if _, has := entry.Metadata[apitypes.MetadataKeyDuplicateOfCandidate]; has {
		return nil
	}
	md := withMetadata(withMetadata(entry.Metadata,
		apitypes.MetadataKeyDuplicateOfCandidate, candidate.ID),
		apitypes.MetadataKeyDuplicateOfSimilarity, formatSimilarity(similarity))
	internalMD, err := s.internalizeMetadata(ctx, md)
	if err != nil {
		return err
	}
	entry.Metadata = internalMD
	return nil
}

// formatSimilarity renders a cosine similarity with 3 decimals: enough to rank
// and read, short enough to stay in metadata.
func formatSimilarity(f float64) string {
	return strconv.FormatFloat(float64(int(f*1000+0.5))/1000, 'f', 3, 64)
}
