# D60 — Raw fallbacks stay out of injection (refines D42)

**Status:** Accepted

**Context:** When extraction finds nothing durable, the text is kept as-is and tagged
`metadata.extraction=no-durable-facts` ([D42](D42-no-durable-facts-is-not-a-failure.md)), so nothing is lost and the
same empty answer is not paid for twice. The tag was only read by the retroactive-extraction job: ranking and
injection ignored it, so an entry the model itself judged worthless competed for the three per-prompt slots.

Measured on a real store (86k active entries, 2 weeks): 3 such entries, all 8,000-character chunks of scraped DOM
captured from browser-driven sessions. Two of them carried `inject_count` 1 and 3 — they had been served as
primary hits to injection, and the context block truncated them to 240 characters of half an HTML tag.

**Decision:**

- `Filter.ExcludeRaw` drops entries tagged `no-durable-facts`. The HTTP layer sets it for **every** `purpose: "inject"`
  call, which covers both hook paths (per-prompt search and the session digest, which reads `/recent`).
- A deliberate lookup keeps them: the raw text is the only evidence of what a capture saw, and hiding it from search
  would make exactly this class of bug unreachable. `excludeRaw: true` (`excludeRaw=1` on `/recent`) opts in.
- `includeRaw: true` (`includeRaw=1`) overrides the injection default, so an operator can inspect what an injection
  would have seen.
- Every response now carries `raw: true` on those entries (derived from the metadata key, never persisted), so a
  client does not have to know the internal key to tell an audit artifact from a fact.
- `InsightsTotals` gained `raw_no_facts` (the population) and `injected_raw` (the subset that reached a model). The
  second number is the measurement that exposed the defect; after this decision it can only shrink.
- The hook re-checks the tag in `InjectableEntries`, so a server that still returns one cannot get it injected
  while a deployment lags.

**Why not delete them:** they are the audit trail of a capture the extractor could not use — the only record that a
client sent markup instead of prose. Deleting turns a visible 0.04% into an invisible one. The other half of the fix
is at the source, and that is #122's follow-up: refuse markup at the write path instead of storing it as a fact.

**Not done:** the WebUI list does not show the badge yet (the field is there); and the `selfdocs` source keeps its
own separate exclusion.
