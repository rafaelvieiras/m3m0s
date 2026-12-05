package store

import (
	"strings"

	"github.com/rafaelvieiras/m3m0s/internal/schema"
)

// DiversityThreshold is the cosine above which two candidates are the same
// fact for selection purposes (D61). At 0.95 the population that reaches it
// in a real base is small (~0.3% of entries in a 86k store) and each pair is
// the same fact twice: different session, different language, or the same
// text captured in another domain. At 0.90 the group grows to ~5.8% and
// stops meaning "same fact" — it starts meaning "same topic".
const DiversityThreshold = 0.95

// diversityPoolFactor is how many candidates are fetched per requested slot
// when the diversity pass is on. Three is enough to skip a cluster of
// duplicates and still fill the block (the worst cluster measured had 6
// entries, but those were consecutive only because of a single query).
const diversityPoolFactor = 3

// selectDiverse returns up to limit candidates, never two of them above
// threshold cosine of each other (D61). Order is preserved: the first
// candidate always wins its cluster, since the list arrives ranked.
//
// A skip never shrinks the result: once the distinct candidates are
// exhausted, the remaining slots are filled from the skipped ones in ranking
// order. Returning two memories than one is worse than returning a repeat —
// three slots of one fact beat one slot and two holes.
//
// threshold <= 0 disables the pass (every candidate is kept, by rank).
func selectDiverse(scores []candidateScore, limit int, threshold float64) []candidateScore {
	if limit <= 0 || len(scores) <= 1 || threshold <= 0 {
		if len(scores) > limit && limit > 0 {
			return scores[:limit]
		}
		return scores
	}
	selected := make([]candidateScore, 0, min(limit, len(scores)))
	var skipped []candidateScore
	for _, c := range scores {
		if len(selected) == limit {
			return selected
		}
		if repeatsSelected(c, selected, threshold) {
			skipped = append(skipped, c)
			continue
		}
		selected = append(selected, c)
	}
	for _, c := range skipped {
		if len(selected) == limit {
			break
		}
		selected = append(selected, c)
	}
	return selected
}

// repeatsSelected reports whether c carries the same fact as one of the
// already-selected candidates. Without an exact vector (keyword-only search)
// only an identical text counts — cheaper and honest, since ranking there has
// no cosine to begin with.
func repeatsSelected(c candidateScore, selected []candidateScore, threshold float64) bool {
	for _, s := range selected {
		if c.vec == nil || s.vec == nil {
			if normalizedContent(c.entry.Content) == normalizedContent(s.entry.Content) {
				return true
			}
			continue
		}
		if cosineSimilarity(c.vec, s.vec) >= threshold {
			return true
		}
	}
	return false
}

// normalizedContent folds an entry's text for the no-vector comparison:
// lowercase, no accents, single spaces.
func normalizedContent(s string) string {
	s = foldAccents(strings.ToLower(strings.TrimSpace(s)))
	return strings.Join(strings.Fields(s), " ")
}

// foldAccents replaces the accented letters of Portuguese text with their
// unaccented form, which is all the comparison needs (no full Unicode
// folding: the entries are prose, not identifiers).
func foldAccents(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			return 'a'
		case 'é', 'è', 'ê', 'ë':
			return 'e'
		case 'í', 'ì', 'î', 'ï':
			return 'i'
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			return 'o'
		case 'ú', 'ù', 'û', 'ü':
			return 'u'
		case 'ç':
			return 'c'
		}
		return r
	}, s)
}

// selectDiverseEntriesWithVectors is selectDiverse for an already-ordered
// []schema.Entry plus the vectors fetched for it: used by Recent, which walks
// the in-memory index (which carries no embedding).
func selectDiverseEntriesWithVectors(entries []schema.Entry, vecs map[string][]float32, limit int, threshold float64) []schema.Entry {
	if limit <= 0 || len(entries) <= 1 || threshold <= 0 {
		if limit > 0 && len(entries) > limit {
			return entries[:limit]
		}
		return entries
	}
	scores := make([]candidateScore, len(entries))
	for i, e := range entries {
		scores[i] = candidateScore{entry: e, vec: vecs[e.ID]}
	}
	out := selectDiverse(scores, limit, threshold)
	res := make([]schema.Entry, len(out))
	for i, c := range out {
		res[i] = c.entry
	}
	return res
}
