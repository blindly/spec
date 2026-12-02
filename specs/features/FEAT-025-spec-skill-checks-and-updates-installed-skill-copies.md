---
covers: [skill.go, commands.go, main.go, help.go, spec_test.go]
created: 2026-11-16
id: FEAT-025
status: implemented
title: spec skill checks and updates installed skill copies
type: feature
verified: e6e594a03351e599a92ae8889464ac5fec237569
---

# spec skill checks and updates installed skill copies

## Summary

`spec skill` reports whether the physical managed `spec` skill copy in
the global library (`~/.config/spec/skills/spec`) and its user-level agent
installs still match the version embedded in the running binary. Global
sync rewrites stale or missing copies. The default skill is not copied
into every repo; only an explicit `.spec/skills/spec` fork is repo-local.

## Motivation

`spec init` seeds the skill copies only when they don't exist — they are
snapshots of whatever binary version ran init, and neither `spec init` nor
`spec update` ever refreshes them. When the bundled skill changes (e.g. a
new workflow rule), every repo inited earlier keeps the stale copy with no
way to notice or upgrade. A freshness check plus an update path closes the
loop (REQ-016).

## Requirements

Addresses: REQ-016

## Design

- The update payload is `skills/spec/SKILL.md`, embedded as `specSkill`
  via `//go:embed` — every binary carries its version, so the check is
  offline and needs no version metadata. Global sync materializes it as
  the physical managed library copy, which is the operational source.
- `spec skill` (or `spec skill check`) compares each installed location's
  bytes to the embedded copy and prints one line per location —
  `current`, `stale`, or `missing`. It exits non-zero when any checked
  location is not current, so it can gate scripts or `verify:` entries.
- `spec skill update` / `spec sync --global` writes the embedded
  copy to the managed library and refreshes user-level installs that are
  stale or missing, reporting `current` for those already up to date.
  `spec skill sync --global` remains the compatibility spelling.
- Repo-facing checks report the global skill against user-level install
  dirs rather than expecting repo-local copies.
- Like `spec init`, update writes files verbatim — it does not merge
  local edits; a customized copy is "stale" and gets overwritten, which
  the command reports.

FEAT-026 generalizes this: `check`/`sync` cover the whole resolved skill
set (repo `.spec/skills/`, library `skills:` entries, built-in `spec`),
installed copies are generated into the resolved install dirs,
`update` remains as a `sync --force` alias, and `--global` covers the
user-level dirs.

FEAT-030 changes the install material: repo and library skills install
as symlinks to their source, so "current" means the link resolves — the
byte-compare staleness model above applies to copied installs only
(the embedded bootstrap fallback and the link-failure fallback).

Fork protection (FEAT-033/034) later made plain `sync` *report* a
differing copy as `stale` rather than overwrite it, requiring
`--force` — except the managed `spec` skill: its global library copy and
generated installs are binary-owned update output, so sync overwrites
them unconditionally, same as the built-in managed git hooks. Repo skill
customization belongs in an explicit `.spec/skills/spec` fork (just as hook
customization lives in `.spec/hooks/`).

## Acceptance Criteria

- [x] `spec skill` prints per-location status (current/stale/missing)
- [x] `spec skill` exits non-zero when any global copy or install is stale or missing,
  zero when all are current
- [x] `spec skill update` rewrites stale/missing copies to match the
  embedded skill and leaves current copies untouched
- [x] `--global` checks/updates the user-level skill dirs
- [x] Unit tests cover the three statuses, the exit code, and update
