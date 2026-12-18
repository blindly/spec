---
covers: [internal/cmdskill/skill.go, internal/cmdskill/init.go, main.go, internal/cmddoc/help.go, internal/cmdskill/spec_test.go, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go]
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
- Matching links serve current source content; missing installs can be
  regenerated. Repo-target copies that differ from their source are stale;
  repository `update` is a `sync --force` alias.
- At user level, FEAT-077 governs sync/update: the source and install must
  be understood before replacing or pruning them. A verified copy remains
  a copy; unknown or locally changed content is reported and preserved.
  `--force` does not override global ownership or version checks.

## Acceptance Criteria

- [x] `spec skill` prints per-location status (current/stale/missing)
- [x] `spec skill` exits non-zero when any global copy or install is stale or missing,
  zero when all are current
- [x] `spec skill update --global` repairs missing or verified stale managed
  installs and preserves current or ambiguous paths
- [x] `--global` checks/updates the user-level skill dirs
- [x] Unit tests cover the three statuses, the exit code, and update
