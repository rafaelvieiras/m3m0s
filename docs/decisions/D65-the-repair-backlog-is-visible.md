# D65 — The repair backlog is a number, not a log line

**Status:** Accepted

**Context:** when the extraction provider is slow or down, a capture is stored
raw (`metadata.extraction=raw-fallback`, D40) and the fact only exists as
transcript text until `RunRetroactiveExtraction` picks it up — 25 memories per
run, one run per configured interval. Nothing reports that backlog. In the
incident that opened #65, 127–136 payloads landed in the hook spool and the
entries that did reach the server as raw text were invisible: no counter, no
page, no alert. The job logs a line per failure and nothing else.

The other half of the same file is settled material: entries the model read and
found nothing durable in (`no-durable-facts`, D42) are kept for audit and
skipped forever. Without separating the two, "raw" looks like one growing pile.

**Decision:**

- `GET /insights/overview` gains `raw_repair`, computed in the same pass over
  the index (it costs nothing extra):
  - `pending` — active memories that never went through extraction and are not
    settled: exactly what the job will chew through next, oldest first. Same
    predicate as the job (`isExtractionPending`), so the number cannot drift
    from the behaviour.
  - `raw_fallback` and `no_durable_facts` — the pile, split into what a repair
    can still fix and what is settled for good.
  - `last_run_at`, `last_processed`, `last_failed` — the outcome of the last run.
    A run that fell back to raw counts as failed even though the API answered:
    the memory was not repaired.
- `isExtractionPending` also skips **soft-deleted** entries. The job used to try
  to repair them, paying an extraction call for a row the next hard delete
  removes.
- The WebUI Insights page renders the three numbers, with the last run for
  context, and `m3m0s insights show` prints one line for it.

**Why not a job status endpoint:** the question an operator asks is "is the
memory missing facts right now", not "did the job run". The backlog answers the
first; `last_*` answers the second when the first looks wrong.

**Why not alert on it:** the threshold is a judgement about how long a fact may
stay raw. `pending` is the input for that judgement (a metric, a check, a
dashboard) and is deliberately not wired to anything yet — the next step is a
number in front of someone, not a rule invented here.

**Addition (2026-12-05, found while deploying the first version): the tag must
not survive the repair.** The retroactive job copies the metadata of the entry
it is repairing into every fact it creates, so a repaired raw fallback handed its
own `metadata.extraction=raw-fallback` (and the `capture=auto` marker) to the
facts it produced. The facts were healthy — they came out of a successful
extraction — but the tag made `raw_repair.raw_fallback` count them forever, and
`isExtractionPending` skips anything with a `source_content_ref`, so those
entries could never be repaired again: the backlog grew and never drained. In
production that accounted for every one of the 98 entries reported as raw
fallbacks. Two changes follow from it:

- `withExtractedMetadata` builds the metadata of a fact produced by extraction:
  the parent's metadata plus `source_content`, **minus** `extraction` and
  `capture`. Both describe the input of the extraction, never its output.
- migration `00010` clears the leaked pair from stored rows. The condition is
  the combination the write path never produces — the tag together with a
  `source_content_ref` — because a piece that failed extraction has no
  reference. It matches no row on a clean database.

The lesson worth keeping: a number that only grows is not telemetry, it is a
symptom. Comparing `raw_fallback` with `pending` is what exposed this — a
repairable pile that stops being repairable shows up as a fixed count with a
zero next to it.
