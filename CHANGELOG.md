# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.11.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.10.0...v0.11.0) (2026-12-05)


### Features

* **domains:** a scratch agent directory is not a project ([1527623](https://github.com/rafaelvieiras/m3m0s/commit/1527623dd549c40511d880233caf12aa784848e6)), closes [#128](https://github.com/rafaelvieiras/m3m0s/issues/128)


### Bug Fixes

* **store:** do not let a repaired raw fallback tag its own facts ([edd4e8a](https://github.com/rafaelvieiras/m3m0s/commit/edd4e8adab0705f81414d571d71930b3bcc75135))

## [0.10.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.9.0...v0.10.0) (2026-12-05)


### Features

* **domains:** scope worktree sessions to their project and flag cross-domain duplicates ([2296437](https://github.com/rafaelvieiras/m3m0s/commit/2296437730b3423c0136a0f283945b96286a1b04))
* **insights:** expose the extraction repair backlog ([e403c5c](https://github.com/rafaelvieiras/m3m0s/commit/e403c5c853a3cd8ef48129393d8ed3638536b56f))


### Bug Fixes

* **webui:** pass the locale tag to the repair card date ([7bc49b0](https://github.com/rafaelvieiras/m3m0s/commit/7bc49b0ed42390e9cccf26d40ad91f594ef97429))

## [0.9.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.8.1...v0.9.0) (2026-12-05)


### Features

* **recall:** injection hygiene — raw fallbacks, diversity, cancelled reads (D60–D62) ([fc929b7](https://github.com/rafaelvieiras/m3m0s/commit/fc929b7c165411d2d2bf003983a8eef777c8850e))

## [0.8.1](https://github.com/rafaelvieiras/m3m0s/compare/v0.8.0...v0.8.1) (2026-11-06)


### Bug Fixes

* **search:** narrow the recency band to 0.01 ([790d43c](https://github.com/rafaelvieiras/m3m0s/commit/790d43cf1d92911f27bd7db573f0fcbe3c8410dc))

## [0.8.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.7.0...v0.8.0) (2026-11-06)


### Features

* **hook:** session-start digest prefers rules and preferences (D57) ([ff7a809](https://github.com/rafaelvieiras/m3m0s/commit/ff7a80964b2464ffdc013893cb2ac4c381f5b9f8))
* **search:** recency breaks near-ties in the ranking (D59) ([1da4f8e](https://github.com/rafaelvieiras/m3m0s/commit/1da4f8ea593b3bc66ed6630c5a61823f88fa8671))
* separate injection telemetry from real reads (D58) ([2a72514](https://github.com/rafaelvieiras/m3m0s/commit/2a7251487ace19edfb994deeb30a6a08af5baa33))


### Bug Fixes

* **extract:** stop recording conversation narration and metadata labels ([547f0bc](https://github.com/rafaelvieiras/m3m0s/commit/547f0bc1e1e0f204725da8d2730992a8edb13241))
* **hook:** calibrate per-prompt recall floor to 0.55 (D56) ([f1564d4](https://github.com/rafaelvieiras/m3m0s/commit/f1564d4fcd3ed0350ea7aca7b9294cbf5c2b352f))

## [0.7.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.6.0...v0.7.0) (2026-10-29)


### Features

* native MCP streamable http endpoint ([#115](https://github.com/rafaelvieiras/m3m0s/issues/115)) ([abb7bed](https://github.com/rafaelvieiras/m3m0s/commit/abb7bed1bfb9336e0d4d038af396196b3499e62a))
* **openwebui:** add filter function integration ([#111](https://github.com/rafaelvieiras/m3m0s/issues/111)) ([39e8d8b](https://github.com/rafaelvieiras/m3m0s/commit/39e8d8b595c99f10a181aed866a157b633105678))


### Bug Fixes

* **webui:** contrast, focus and locale fixes ([#112](https://github.com/rafaelvieiras/m3m0s/issues/112)) ([7f5d086](https://github.com/rafaelvieiras/m3m0s/commit/7f5d086117283dc7e9b0bf7abd62600d05245085))

## [0.6.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.5.0...v0.6.0) (2026-10-24)


### Features

* reversible manual delete with trash and undo ([#110](https://github.com/rafaelvieiras/m3m0s/issues/110)) ([f2ffd64](https://github.com/rafaelvieiras/m3m0s/commit/f2ffd64041835fe34f5d4bb9c4fc686ad7589e26))
* **webui:** confirm dialogs for running jobs and changing intervals ([#107](https://github.com/rafaelvieiras/m3m0s/issues/107)) ([cb67bd4](https://github.com/rafaelvieiras/m3m0s/commit/cb67bd4cd41e970432d78381f5e7a9a8b8534f67))
* **webui:** create API key from the UI, kind filter, memory health ([#108](https://github.com/rafaelvieiras/m3m0s/issues/108)) ([dd91749](https://github.com/rafaelvieiras/m3m0s/commit/dd91749b47990b6b5de44d3cf3d146a0339dcf91))

## [0.5.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.4.0...v0.5.0) (2026-10-23)


### Features

* **webui:** simple mode, onboarding and UX fixes ([#102](https://github.com/rafaelvieiras/m3m0s/issues/102)) ([7d85747](https://github.com/rafaelvieiras/m3m0s/commit/7d857476959aae2b7863d24e4ccd695e0beb04b6)), closes [#101](https://github.com/rafaelvieiras/m3m0s/issues/101)

## [0.4.0](https://github.com/rafaelvieiras/m3m0s/compare/v0.3.0...v0.4.0) (2026-10-22)


### Features

* i18n for the site and the WebUI (en, pt, es) and SEO/LLM discoverability ([#97](https://github.com/rafaelvieiras/m3m0s/issues/97)) ([8a9ce27](https://github.com/rafaelvieiras/m3m0s/commit/8a9ce27428bfa28b9b06469fb1d1663adb064726))

## [Unreleased]

## [0.3.0] - 2026-10-20

### Added

- Accounts: the first account is created without an API key (D52), straight from the WebUI first-run page.
- Plugin packaging and CI publishing for the pi, opencode, Claude Code and Hermes integrations (npm, marketplace).
- Astro website with a usage guide, brand assets and a README banner.

### Changed

- CI uses conventional commits, release-please and GoReleaser.

## [0.2.0] - 2026-10-18

### Added

- Per-prompt recall (D44, D47): `m3m0s hook claude-code --inject` searches memory by the prompt
  and injects up to 3 hits above a cosine floor (0.60), skipping prompts without a topic-bearing
  term. Hits from another `code:` project must clear the floor plus 0.10.
- Query-term correction (D51): a misspelled name in a search is repaired against the index
  vocabulary (`correctedQuery` in the response) and the hook gate tolerates the typo.
- Read-only MCP mode (D45), `pi` capture and recall extension (D46), opencode plugin (D49) and
  Hermes memory provider with an `m3m0s_search` tool (D50).
- Fact extraction is capped at 10 facts per piece (D43); domain categories are English (D48).
- Durable ingest queue (D40, #68): an accepted `POST /memories` is persisted in SQLite
  (`ingest_queue`) before the server answers and processed by a bounded worker pool
  (`M3M0S_INGEST_WORKERS`). A failed extraction is retried with backoff and only the last attempt
  stores the piece raw, tagged `metadata.extraction=raw-fallback`. Operations survive a restart,
  `GET /memories/pending/:id` reads the table, the queue is capped (`M3M0S_INGEST_QUEUE_MAX`, `503`
  + `Retry-After`) and Insights shows its depth.

### Fixed

- Capture hook: a payload the server accepted (202) but did not finish processing in time
  (slow extraction) is no longer spooled again nor reported as "server unavailable", and one slow
  operation no longer stops the spool replay (#65). `client.Add` returns an `AcceptedError` in
  that case.
- Fact extraction: the per-piece budget and HTTP timeout are configurable
  (`M3M0S_EXTRACT_TIMEOUT`, default raised from 20/25 s to 45 s) and an optional
  `M3M0S_EXTRACT_FALLBACK_MODEL` serves the retry attempt (#65).

- Secret redactor: key names with a prefix or suffix (`TEST_USER_PASSWORD=`, `access_token=`,
  `CLIENT_SECRET=`) were missed because `\b` does not match after `_`. It now also knows
  `senha`/`pwd`/`passwd`, narrative forms ("the password is ..."), short low-entropy values,
  `Authorization: Basic|Bearer`, `user:password@host` URLs and more provider formats, keeps the
  key name, and skips placeholders. The high-entropy layer no longer replaces identifiers
  (camelCase, snake_case, branch names, file paths) with `[REDACTED]`.
- Source blobs (D21) are redacted on the write path too.

### Added

- Per-kind retention (D39, revises D22), shadow mode: a half-life by nature of fact (durable kinds 365 d,
  `other` 90 d, `state` 21 d, `noise` 7 d) with a hub bonus, an optional cap for an expired
  `valid_until` (off) and access counted per day. The Insights page, `GET /insights/overview` and
  `m3m0s insights show` compare the old and new scores per kind at now/+30/+60/+90 days. The default is
  unchanged: `forget-sweep` keeps the legacy score until `M3M0S_RETENTION_MODEL=per-kind`. Dry-runs can
  preview either model (`forget-sweep --dry-run --model per-kind`); `m3m0s kind retention` checks both
  against a labelled sample offline. Parameters: `M3M0S_RETENTION_*`.
- Fact nature (D38): every new fact gets a `kind` (`decision`, `rule`, `preference`, `gotcha`,
  `procedure`, `state`, `noise`, `other`) from the extractor in the same call (`kind_source=llm`) or a
  conservative heuristic (`heuristic`); existing rows are not rewritten and read as `other`. `kind`
  is in the memory JSON, filters `search`/`recent`/MCP (`--kind`), is correctable with `memory_update`
  (`manual`, never overwritten), and its distribution is on the Insights page. Optional backfill
  `m3m0s kind backfill estimate|start|status|cancel` (confirmation, rate limited, resumable);
  `m3m0s kind sample|report` and an extractor golden file for measuring agreement. Groundwork for a
  per-kind retention policy.
- `m3m0s maintenance redact-scan [--apply]`: scans stored entries and source blobs with the
  current redactor. Dry run by default; reports ids/hashes and rule ids only (never values).
  `--apply` re-redacts blobs in place; entries are only listed for manual review.

- Memory health dashboard (D37, migration 00006): an Insights page in the WebUI, `GET
  /api/v1/insights/overview` and `m3m0s insights show [--json]` with totals, distributions
  (domain, tool, age, text length), `valid_until`/pinned/never-accessed counts, soft-deleted
  per day and the forgetting outlook (cold now, waiting for hard-delete). A new manual,
  cancellable, read-only job `insights-hygiene` (`POST /api/v1/insights/hygiene/run|cancel`,
  `GET /api/v1/insights/hygiene`) finds identical and near-identical memories (cosine
  0.98/0.95/0.92, same domain versus across domains and tools, using the in-memory int8
  index and no extra vectors) and low-value candidates in the `codigo` domain, and stores
  one small JSON report. It never changes memories; examples are truncated and exclude
  secrets. Tuning: `M3M0S_INSIGHTS_CPU_PERCENT`, `M3M0S_INSIGHTS_MAX_MINUTES`.
- Embedding settings in the WebUI and CLI (D36, issue #39 phase 3): an Embedding page
  (provider, model, dimensions, enable, write-only API key) with the 409 confirmation
  flow (stale counts plus approximate token/cost estimate), and a re-embedding panel with
  start, cancel, progress bar and ETA. New `m3m0s embedding show|set|estimate|reembed
  start|status|cancel [--watch]`; the key is read from stdin or an environment variable,
  never from an argument, and is never printed.
- Re-embedding job (D36, issue #39 phase 2): after a model or dimensions change, a manual,
  cancellable, resumable job re-embeds the rows outside the active vector space in
  batches (rate limited, with retry and backoff), with progress on the Jobs page;
  `POST /api/v1/embedding-config/reembed/estimate` returns pending rows, approximate
  tokens and, for known OpenAI models, the estimated cost before confirming.
- Accounts (D35, migration 00004): first-run onboarding in the WebUI, username/password
  sign-in with revocable server-side sessions (HttpOnly cookie, CSRF header, login
  throttling), a password reset page reached from a single-use link, and
  `m3m0s user list|add|reset|delete` (API key only). API keys keep working
  unchanged for hooks, MCP and the CLI.
- Project scope (D34): `project=X` recalls global memory plus that project's,
  `scope=project-only|global` narrows it, project entries can override a
  contradicted global entry inside the project only, and `PATCH project` promotes
  or moves entries. `m3m0s project set|unset|list|show` maps directories to
  projects (`~/.m3m0s/projects.json`); the hooks and the MCP server use it, and
  sessions with no project recall only global memory. `GET /stats` adds
  `countByProject`.
- Provenance fields (D33, migration 00003): optional `model` and `project` on entries,
  accepted and returned by the API, MCP tools, CLI and WebUI, and usable as exact
  filters in search, recent and the injection preview. The Claude Code hook records
  the model from the transcript and the project from `M3M0S_PROJECT`;
  `M3M0S_INJECT_SOURCE`/`M3M0S_INJECT_PROJECT` filter SessionStart injection.
  Dedup only compares entries of the same project.
- `m3m0s eval <golden.json>`: recall@k, mean injected tokens and latency per
  ranking mode over a golden dataset (D30).
- SQLite FTS5 index over memory content (migration 00002, backfilled on first start).
- On-disk capture spool (`~/.m3m0s/spool`): payloads the server does not accept
  are saved and replayed (oldest first, idempotent) by the next capture hook or
  by `m3m0s doctor --replay`; capped at 500 files, 30-day retention, dead-letter
  directory for payloads the server keeps rejecting.
- `m3m0s doctor`: checks credentials, server, API key, Claude Code hooks, spool
  and recent hook failures.
- Timestamps in hook log lines.
- `Stop`, `UserPromptSubmit` and `PostToolUse` capture events as a safety net
  for abrupt session ends: they only stat the transcript until it grew by 16 KB
  and holds 4000+ characters of new text.
- `doctor` reports whether `m3m0s` is configured as an MCP server in Claude Code
  and opencode, and which optional hook events are missing.
- Ingestion boilerplate filter (issue #53, D12 addendum): the automatic capture path (the
  Claude Code hook) no longer turns tooling text into memories. Versioned, data-driven rules
  (id, scope `segment|fact`, regex anchored on a full template, action `drop|tag`) ship as
  defaults: the extractor's own prompt and JSON schema, session-continuation and compaction
  boilerplate and commit-message generator prompts are dropped; diff arithmetic (byte
  sizes, insertion counts) is only tagged `metadata.filtered_by=<rule id>` for review.
  Segment rules run before extraction (saving tokens), fact rules after it. Modes
  `off|tag|drop` globally and per rule, and an operator rules file, via
  `M3M0S_FILTER_MODE`, `M3M0S_FILTER_MODES` and `M3M0S_FILTER_RULES`. Explicit writes
  (`memory_add`, API, chat, watch) and pinned content are never filtered. Per-rule
  seen/dropped/tagged counters appear in `GET /api/v1/insights/overview`, the Insights
  page and the server log. `m3m0s filter replay` shows the hits over a stored database
  (opened read-only) or text files without writing anything. `POST /api/v1/memories`
  accepts `capture` and answers with `filtered`.

### Changed

- Hybrid search (D32): the default `mode` fuses the vector ranking with the 3 best
  FTS5 keyword hits; `vector` and `keyword` remain selectable. Recall on the
  maintainer's 38-query golden set: recall@1 0.71 → 0.84, recall@3 0.84 → 0.90,
  recall@5 and @10 unchanged. Search falls back to keyword if the embedding
  provider fails.
- `Add` embeds the content once instead of twice.
- The OpenAI key is optional: without it the server runs keyword-only.
- `search` accepts `mode` and `maxTokens`; responses carry `estimatedTokens`.
  The SessionStart injection is capped at `M3M0S_INJECT_MAX_TOKENS` (default
  1000, `0` = no cap) and the WebUI preview reports its token estimate.
- Search and dedup use an in-memory int8 vector index with exact re-ranking
  (D31): 20x faster and 140x less allocation per query on a 27k-entry domain.
- Long session digests are split into chunks at message boundaries instead of
  being truncated at 40000 characters.

### Fixed

- Memory: the in-memory vector index no longer reallocates (and briefly doubles) its
  ~120 MB backing array on the first insert after boot; vectors now live in fixed-size
  blocks. Cuts the post-boot RSS peak by ~80 MB on a 78k-entry index.
- Re-embedding progress no longer ends as "62/81" when rows leave the pending set during
  the run (deleted, or re-embedded by a normal edit): they are now reported as `skipped`
  and `done + errors + skipped == total` after a clean run.
- Search no longer fails for a domain with more than ~32,700 entries (SQLite's
  bound-variable limit).
- A failed capture no longer loses data: the per-session checkpoint advanced
  before the POST, so a failure dropped those transcript lines for good.

## [0.1.0]

Initial public release.

### Added

- Single static Go binary (no CGO) with `serve` (HTTP API), `mcp` (MCP server),
  `hook` (agent hooks), `watch` (file watcher) and CLI commands.
- HTTP API under `/api/v1` with API key authentication; `/health` endpoint.
- MCP server exposing memory tools to any MCP-capable client.
- Memory model with four orthogonal scope/domain axes.
- LLM-based fact extraction from sessions and documents, chunked, with forced
  JSON output and per-chunk retry.
- Deduplication, lightweight knowledge graph and temporal facts
  (`valid_until` set on contradiction).
- Automatic forgetting with decay and `pinned` memories; memory layers.
- Claude Code hooks for automatic capture (`PreCompact`, `SessionEnd`) and
  context injection (`SessionStart`), with secret redaction.
- Asynchronous add with a short timeout.
- In-process job system with history, manual runs and runtime interval control.
- SQLite storage with versioned migrations; deduplicated blob store for source
  content.
- Embedded React WebUI: browse and edit memories, jobs, injection preview and a
  floating chat (RAG questions, saving via tool calling).
- Embedded project documentation, self-indexed at startup.
- Golden queries and `recall@k` memory evaluation.
- Docker image (multi-stage build, non-root, health check).

[Unreleased]: https://github.com/rafaelvieiras/m3m0s/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/rafaelvieiras/m3m0s/releases/tag/v0.1.0
