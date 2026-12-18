---
covers: [internal/cmdcheck/imported.go, internal/cmdcheck/imported_test.go, internal/cmdcheck/import.go, internal/cmdcheck/validate.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-11
id: FEAT-106
promoted_from: IDEA-012
status: implemented
title: Imported-document freshness checks
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Imported-document freshness checks

## Summary

`spec import` records the source path of an imported document but not its
content, so an imported reference can silently drift from the file it came
from. Imports now record a SHA-256 of the source bytes. `spec check` warns
when an unfrozen import's source changed or disappeared, and a new
`spec imported` command group reports freshness, freezes an import as an
intentional snapshot, unfreezes it, and refreshes it in place while
protecting local edits.

## Motivation

Imported documents are used as living references — project background, a
sibling repo's architecture notes, design records. When the source changes,
the imported copy is stale, but nothing signals that. Copying by hand loses
the link entirely. Conversely, sometimes the copy is deliberately a snapshot
taken at a point in time, and warning forever would be noise.

A content hash answers both needs deterministically and offline. Timestamps
are unreliable across checkouts, copies, and sync tools, and remote fetching
would violate the offline-first constraint. Existing imports without a
recorded hash are left alone rather than flagged, so upgrading the tool does
not produce a wall of false positives. The check stays advisory in
`spec check` (warnings never fail it), matching drift and lint; the dedicated
command can gate automation.

Alternatives considered:

- **mtime comparison.** Cheap but wrong after clone/checkout/copy; a source
  restored from git gets a new mtime with identical content.
- **Always fresh until re-imported.** No signal at all, which is today's
  behavior.
- **Fetch remote sources.** Breaks offline-first operation and adds network
  failure modes; remote URLs are out of scope.
- **Refuse to import without a source.** Imports of pasted or generated
  documents are legitimate.

## Requirements

Addresses: REQ-034

## Design

### Recorded metadata

At import time `spec import` stores:

- `source:` — the source path, unchanged in meaning from today. Paths inside
  the repository are normalized to repository-relative slash form; outside
  paths are cleaned absolute paths.
- `source_hash:` — lowercase hex SHA-256 of the raw source file bytes.
- `source_frozen: true` — only when imported with `--snapshot` or later
  frozen; absent otherwise.
- `imported_body_hash:` — SHA-256 of the imported body as written, used to
  detect local edits before a refresh.

Carried frontmatter from the source document still wins for ordinary keys,
but `source`, `source_hash`, `source_frozen`, and `imported_body_hash` are
tool-owned and always overwritten. `spec import --snapshot <file>` imports a
deliberate snapshot: it records the hash but marks the import frozen so it
never warns.

### Freshness rules

An import is **tracked** when it has a `source_hash:` field. Untracked
imports (older imports, hand-written `source:` entries, or imports created
before this feature) are ignored by every freshness report — no warning, no
failure.

For a tracked, non-frozen, unarchived import:

| state | condition | `spec check` | `spec imported check` |
|---|---|---|---|
| fresh | source exists, hash matches | silent | listed `fresh`, exit 0 |
| stale | source exists, hash differs | WARN | listed `stale`, exit nonzero |
| missing | source cannot be read | WARN | listed `missing`, exit nonzero |
| frozen | `source_frozen: true` | silent | listed `frozen`, exit 0 |

`spec check` never fails because of an import; `spec imported check` exits
nonzero when any tracked, unfrozen import is stale or missing so CI can use
it directly. `spec imported check [ID...]` accepts optional IDs to narrow the
report and supports `--json` per ADR-006 (`id`, `title`, `status`, `source`,
`frozen`, `tracked`, `path`; deterministic order, arrays never null).

### Commands

- `spec imported check [--json] [ID...]` — report state, human table or JSON.
- `spec imported freeze <ID>...` — set `source_frozen: true`; the import is
  now an intentional snapshot.
- `spec imported unfreeze <ID>...` — remove `source_frozen`; freshness
  warnings resume.
- `spec imported refresh <ID>...` — re-read `source:`, replace the body and
  update `source_hash`/`imported_body_hash`, preserving id, title, status,
  creation date, and other frontmatter. If the stored body no longer matches
  `imported_body_hash`, the import has local edits and refresh refuses
  unless `--force` is passed. A missing or unreadable source is an error for
  the named import. Frozen state is preserved: refreshing a snapshot updates
  the snapshot; it does not thaw it.

### Paths and missing files

Relative `source:` paths resolve against the repository root. Missing or
unreadable sources are reported, never treated as empty content, and never
delete or rewrite the imported spec. `refresh` on a missing source fails
without changing the file.

### Non-goals

No remote/URL sources. No automatic re-import. No rewrite of untracked
imports unless explicitly refreshed. No warning on untracked imports.

## Acceptance Criteria

- [x] `spec import` records `source_hash` and `imported_body_hash`; a source
      path inside the repo is stored repository-relative.
- [x] `spec import --snapshot` records the hash and `source_frozen: true`.
- [x] `spec check --repo` warns for stale or missing tracked, unfrozen,
      unarchived imports and never fails because of them; untracked imports
      produce no warning.
- [x] `spec imported check` reports fresh/stale/missing/frozen, supports
      optional IDs and `--json`, and exits nonzero on stale or missing.
- [x] `spec imported freeze`/`unfreeze` toggle `source_frozen`, and a frozen
      import no longer triggers check or imported-check failures.
- [x] `spec imported refresh` updates body and hashes while preserving the
      spec ID and metadata, refuses local edits without `--force`, and errors
      without modifying the spec when the source is missing.
