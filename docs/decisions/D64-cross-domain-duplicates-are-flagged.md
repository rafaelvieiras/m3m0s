# D64 — A duplicate in another domain is flagged, never merged

**Status:** Accepted

**Context:** `findDuplicate` compares a new fact only against entries of the
**same domain**, above 0.95 cosine, and merges at or above it. Two consequences
measured on a real memory (86k active entries):

- 436 pairs at >= 0.95 lived in **different** domains and were never compared:
  the same fact captured in two projects, or a rule that should probably be
  global. It lives twice, and neither copy knows about the other.
- Pairs that differ only in a number ("134 insertions" vs "172 insertions",
  consecutive releases of the same file) sit at 0.92–0.95 and look like a
  paraphrase. A merge keeps one of the two numbers and drops the other, which is
  silent data loss on a fact that is not a duplicate at all.

**Decision:**

- **Same domain:** dedup is unchanged (auto-merge at `DedupSimilarityThreshold`)
  **except** when the two texts carry different numbers or identifiers. In that
  case the pair is linked as *related* (as it would be below the threshold) and
  the new entry is stored as its own memory. The guard is `numbersConflict`: it
  compares the set of numeric tokens and long hex runs (hashes, digests, commit
  ids) on both sides; a text with no numbers never conflicts.
- **Other domains:** after the same-domain search, the closest entry of any
  other domain is looked up (`crossDomainCandidate`, one vector query,
  soft-deleted/expired/raw-fallback entries skipped). At or above
  `DedupFlagSimilarityThreshold` (0.93, `M3M0S_DEDUP_FLAG_THRESHOLD`, `off` or
  `0` disables) the new entry gets `metadata.duplicate_of_candidate=<id>` and
  `metadata.duplicate_of_similarity`. Nothing is merged, nothing is deleted, and
  the candidate is not touched.
- The flag is set once and never overwritten: the first candidate is the
  reference. The number guard applies here too — a pair whose numbers disagree
  is not flagged, because it is not the same fact.
- The memories indexed about m3m0s itself (`source=selfdocs`) are skipped: a
  documentation chunk that repeats a sentence in another domain is not a
  duplicate anyone needs to review.

**Why a flag and not a merge:** a cross-domain duplicate can be right. Two
projects may genuinely share a fact, and only the person who owns the memory can
say whether it is a global rule or two local truths. A merge would decide that
silently; a flag puts the decision where it belongs, and the hygiene analysis
(#54's cross-domain counters, the duplicate-review queue of #7) has something to
count.

**Why 0.93 for the flag and 0.95 for the merge:** the flag costs nothing when it
is wrong (a metadata line, no data change), so it can afford to be greedier than
the operation that deletes a memory from the active set.

**Measured before deciding (2026-12-05, one production instance):** 886 pairs at or
above 0.95 inside a domain had survived dedup; see
[the audit](../audits/duplicate-audit-2026-12-05.md) for the causes and for why the
residual is a reconciliation pass and not a write-path rule.

**Known limitation:** the number guard is textual. It catches `134` vs `172` and
two different hashes; it does not know that "two weeks" and "14 days" are the
same quantity, and it does not compare units. Erring on the side of "not a
duplicate" costs a redundant memory; erring the other way loses a fact.
