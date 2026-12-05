# D63 — A worktree session scopes to its project, not to its directory

**Status:** Accepted

**Context:** the capture hook derives its domain from the working directory —
`code:<basename(cwd)>` (`hookDomainFromCwd`, the same rule as `m3m0s watch`,
D11/D14). A session that runs inside a git worktree lives in
`<home>/worktrees/<project>/pi-worktree-<uuid>-s0-0`, so the basename is the
instance name: a uuid. Every worktree became its own project.

On a real memory (86k active entries) that was 27 domains, 910 entries, one
domain per day with 39–55 entries each: the same project counted as 39
projects in the statistics, its facts never deduplicated against the parent's,
never retrieved together with it. The pattern is not specific to one agent —
any client that runs a subagent in a worktree hits it.

The same shape exists for subagents that name their directory `agent-<hash>`
(674 entries here): the parent is simply not in the name.

**Decision:**

- The domain is derived from the **project the directory belongs to**:
  `internal/project.WorktreeProject(cwd)` returns the project when the path has
  a `worktrees/<project>/<instance>` segment, or when the basename matches
  `^(pi|agent|sub)-worktree-` and has a parent directory. `hookDomainFromCwd`
  uses it, so a capture from `<home>/worktrees/acme/pi-worktree-<uuid>-s0-0` is
  stored in `code:acme`.
- A scratch directory is not a project either (#128): an agent run that got
  only `agent-<hash>` (or `sub-<hash>`) scopes to the parent directory when the
  hash directory sits inside a project, and to a single `code:agent` (or
  `code:sub`) bucket when it sits under a scratch root (`tmp`, `temp`,
  `TemporaryItems`). One bucket beats one domain per run: 22 of those domains,
  524 memories, in one instance.
- The instance keeps its own value in `metadata.origin_domain`, so provenance
  survives a change of rule.
- `Deps.Domain` returns `DomainInfo{Domain, Origin}` instead of a bare string:
  the hook already has the working directory, and a second lookup would repeat
  the same path parsing.
- **Historical rows are not rewritten by a rule.** The instance name carries
  nothing but a uuid, so nothing in the row says which project it was: a
  heuristic would be a silent rewrite of the user's memory. They are moved by
  `m3m0s domains remap --from <old> --to <new>` (dry run first), which keeps the
  old domain in `metadata.origin_domain`, never touches content, embedding or
  `created_at`, and costs no embedding call. `m3m0s domains list` shows what is
  there, with counts, soft-deleted entries and the date range.
- The remap runs through the API (`GET /api/v1/domains`,
  `POST /api/v1/domains/remap`) because the instance that needs it is usually
  remote.

**Why not normalise on read:** the fix has to change what the *stored* domain
means, and a read-time rule would have to be applied in dedup, recall, filters,
statistics, the WebUI and every client — six places to get wrong, forever, for a
defect that exists once. The write path plus an explicit remap fixes it once.

**Why the remap is not automatic:** two of those domains may be the same
project only if the operator says so. The entries are indistinguishable in
content from the parent's, but "indistinguishable" is not "known".
