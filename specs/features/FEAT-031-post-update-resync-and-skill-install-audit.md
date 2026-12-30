---
covers: [internal/cmdupdate/update.go, internal/cmdcheck/check.go, internal/cmdskill/skill.go, internal/cmdskill/spec_test.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdupdate/update_test.go, internal/cmddoc/help.go, README.md, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go]
created: 2026-11-20
id: FEAT-031
status: implemented
title: Post-update resync and skill install audit
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Post-update resync and skill install audit

## Summary

Two holes remain where a harness reads stale skill guidance with no
warning: `spec update` swaps the binary and leaves every managed spec-skill
library copy behind (the old process can't write the new skill), and
`spec check` audits facts/reminders/drift but never looks at skill
installs, so a stale or missing install passes `spec verify` silently.
This spec closes both: update re-syncs installs through the new binary,
and check audits install status like `spec skill` does.

## Motivation

FEAT-030 made repo/library installs live links, but the managed `spec`
skill is still binary-versioned operational guidance. A binary update
silently ages its physical library copy and user-level installs until
someone runs global sync. Meanwhile `spec check` — the gate `verify:`
runs — must report that drift rather than passing silently.

## Requirements

Addresses: REQ-016, REQ-017

## Design

- `spec update` — after the binary is replaced, re-exec **the new
  binary** (the running process still holds the old embedded skill):
  - `spec sync --no-hooks` when cwd is inside a spec-managed repo
    (`mustStore` succeeds). The resync refreshes skill installs,
    pointers, and ignores but never writes git hooks — a binary update
    must not install hooks into a repo merely because it was the cwd
    (TASK-033). Hooks install via `spec sync`/`spec init`; `spec check`
    warns when they are missing or outdated.
  - `spec sync --global` always, covering desired and recorded user-level
    paths, not unrelated harness-local skills (FEAT-083)
  - Best-effort: the update already succeeded, so a sync that exits
    non-zero (e.g. clobber-protected stale copies) prints a note, not
    an error. The note points at the findings above; it must not imply
    that rerunning plain `spec sync` will resolve a protected stale copy.
- `spec check` performs a read-only skill audit. Repo checks retain
  missing, stale/relink, and orphaned failures. Exact copies are valid
  link-fallback installs (FEAT-030); stale output points first at
  `spec skill diff <name>` so users can see what `--force` would discard.
  At user level, verified current copies are valid; report missing/stale
  desired installs, verified obsolete installs, and blocked repairs with
  ownership-aware guidance (FEAT-077). Unrelated local skills are not findings.
  Unsupported versions require a compatible binary, and uncertain ownership
  requires inspection.
- `spec check` and `spec sync` also report installed gates missing from
  both effective hook lists (FEAT-127). This advisory does not count as
  a failing audit or a non-current path, and is visible with `--quiet`.

## Acceptance Criteria

- [x] `spec update` runs `spec sync --no-hooks` (repo, when in one — skills/pointers only, never git-hook writes, TASK-033) and `spec sync --global` via the new binary; failures are notes, not errors. Side-effect syncs pass `--quiet` — suppress routine per-install output; `spec update --verbose` restores the full per-install output, and `spec sync --quiet` exposes the same switch directly
- [x] `spec update` picks the most recent release carrying the platform asset — a broken/incomplete release (empty asset list, e.g. a tag that failed the VERSION check) is skipped with a note, never strands updates; an explicit `--version`-style tag request stays strict; drafts and prereleases are never selected
- [x] `spec check` fails on missing/stale/orphaned or blocked managed state with appropriate diff-first guidance; exact repo copies pass as valid fallback installs
- [x] Tests cover the check audit statuses (FAIL and WARN cases)
