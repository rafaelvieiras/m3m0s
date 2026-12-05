# D61 — An injected block carries distinct facts

**Status:** Accepted

**Context:** The injection block ranks by cosine and nothing else, so when the same fact was captured several times
— another session, another language, another domain — the top three slots can be three paraphrases of one fact. The
block then carries one fact instead of three.

Measured on a real store (86k active entries, 22,663 entries of the last 60 days): 43 clusters at cosine ≥ 0.95,
64 redundant entries (0.3%). Write-time dedup ([D22](D22-memory-layers-automatic-forgetting.md)/#54) does not catch them because
the variants differ in wording, in language, or in domain. Replaying 40 real prompts through the hook: 45 memories
injected across 29 prompts, of which 2 slots (≈4%) were a paraphrase of another memory of the same block. Worst case
seen: three variants of one quality-gate rule (accented Portuguese, unaccented Portuguese, English), pairwise cosine
0.988, occupying all three slots while a distinct fact that also matched was left out.

**Decision:**

- After ranking, a greedy pass keeps a candidate unless its cosine to an already-selected hit is ≥ `Diversity`.
  The pass walks the ranked list and **continues** past a skip; it does not stop.
- `Diversity = 0` disables it (the default for a deliberate lookup). For `purpose: "inject"` calls the HTTP layer
  applies `M3M0S_SEARCH_DIVERSITY` (default 0.95, `off` or `0` to disable); a request may set `diversity` explicitly.
  `/recent` takes the same parameter as `diversity=` and follows the same default, which covers the session digest.
- The candidate pool grows to 3× the requested limit when the pass is on, so a skip does not shrink the block.
- When every remaining candidate is a near-duplicate, the block falls back to the plain top-N: three slots of one
  fact beat one slot and two holes.
- Keyword-only ranking has no vectors; there, only an identical text (case- and accent-folded) counts as a repeat.
- The 1-hop expansion ([D15](D15-light-kg-temporal-fact.md)) runs after the pass and is not diversified: it adds
  entries the query did not find, which the caps of the reader (3 entries / 500 tokens) usually cut anyway.

**Why 0.95 and not 0.90:** at 0.95 a pair is "same fact twice". At 0.90 the population is 5.8% of the base and the
meaning changes to "same topic, different fact" — dropping those would cost real content.

**Not done:** the near-duplicate is discarded silently; nothing records that a variant exists. If it turns out to
matter, the natural place is `related_to` between the variants, written by the pass itself.
