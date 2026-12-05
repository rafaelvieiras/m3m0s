# Duplicate audit — pairs that survived dedup (#54, item 3)

Read-only measurement over one production instance of m3m0s (86,505 active
memories with an embedding, 126 domains, 2026-12-05). Goal: for every pair of
active memories in the **same domain** at or above 0.95 cosine — the threshold
where `findDuplicate` merges — explain how the pair survived.

The vectors used are the stored ones (512-dim `text-embedding-3-small`); the
similarity below is the exact cosine, not the int8 approximation.

## How measured

Export of `id, domain, created_at, metadata, embedding, content` (soft-deleted
memories excluded, because dedup does not compare them), then, per domain, the
full pairwise cosine in blocks. Each surviving pair is classified by, in order:
different numbers/identifiers (`numbersConflict`, D64), same
`source_content_ref`, same second, `related_to` link in either direction, and
finally whether the int8 vectors the index compares fall below 0.95.

## Result

**886 pairs** (0.4% of the 33 million same-domain pairs the blocks touched).

| cause | pairs | what it means |
|---|---:|---|
| linked by `related_to` | 386 | dedup **did** see the pair at write time and scored it in the *related* band (0.65–0.95), so it linked them instead of merging. The pair is known, not lost; the score it measures today is above what it measured then |
| no link at all | 500 | no band was ever assigned: at write time the two vectors were further apart than they are now |
| — of which different numbers/identifiers | 11 | not duplicates at all; D64 now refuses this merge by design and flags nothing |
| — of which int8 cosine below 0.95 | 2 | the quantized index cannot represent the difference; unreachable without comparing exact vectors against everything |

### Why the same pair scores differently at two points in time

500 pairs had no band at write time and measure 0.95–0.98 today, with a median
of 0.963. Two mechanisms fit, and the data cannot separate them without the
re-embedding job's log:

1. **The vector of one side changed after the fact.** `metadata.updated_at`
   also moves on access, so it cannot tell an edit from a re-embed. The
   re-embedding job (#39) rewrote the whole collection; any entry re-embedded
   after its partner was written was compared across two different vector
   spaces (or dimensions) at write time, where `cosineSimilarity` has nothing
   to compare, and became comparable only afterwards.
2. **The score was genuinely below the threshold then**, and the two texts
   drifted closer as they were re-extracted (the same source chunk produces
   paraphrases, and a paraphrase of a paraphrase converges).

The share of pairs whose two members share the same `source_content_ref`
(741 of 886) favours (2) for those: the same source piece was extracted twice,
hours apart (median 7.4 h), and each extraction produced slightly different
wording of the same fact.

### What was fixed

- Cross-domain duplicates are flagged (never merged) and pairs whose numbers or
  identifiers differ are never merged: D64.
- The worktree/subagent domains that kept the same project's facts apart are
  gone from the write path, and the historical ones can be consolidated: D63.

### What is left, and why it is not a bug to fix in the write path

A pair formed across two vector spaces cannot be merged by the code that writes
the second entry: at that moment there is nothing to compare. The same is true
of a pair whose two members were written before the rule existed.

Both are visible today: the hygiene analysis (D37) already counts the
`0.95–0.98` buckets per domain, which is exactly this population. The missing
piece is an **action**: a reconciliation pass that proposes merges from the
hygiene report (or from a one-off scan like this one) for a human to accept.
That is deliberately not implemented here — a merge deletes a memory, and it
needs a review, not a heuristic.
