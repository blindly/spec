---
commit: 4b3e0bff2c6d1ab1f09e1abba19d4fbcd445d0f5
completed: 2026-12-15
created: 2026-12-15
id: TASK-027
kind: bug
status: implemented
title: bare spec init --preset should list presets
type: task
---

# bare spec init --preset should list presets

## Problem

`spec init --preset` with no name errors with
`--preset needs a name (see: spec config preset list)`. The parenthetical
hint is easily misread as `spec init preset list` — which then fails with
`unknown argument "preset"`. Observed in real use: a user exploring the
flag hit two dead ends in a row. A bare `--preset` is a read intent, not
an error — it should print the preset list and exit 0.

## Plan

1. In `cmdInitArgs` (commands.go), when `--preset` has no value (end of
   args, or the next arg starts with `-`), print the preset list and
   return nil — without initializing the repo.
2. `cmdPresetList` (preset.go) requires `mustStore()` for repo presets,
   but `spec init --preset` often runs before a repo exists. Extract the
   listing into a helper that tolerates no repo root: always list
   built-ins and global presets, and include `.spec/presets/` only when
   the directory is present.
3. `--preset <name>` and `--preset=<name>` behavior unchanged. Update the
   init help block and usage strings.
4. Tests in preset_test.go: bare `--preset` exits 0 and lists built-in
   presets; works in a directory with no `.spec/`; `--preset` followed
   by another flag (e.g. `--force`) still errors as before or lists —
   pick one and document it.

## Spec Impact

Behavior change to FEAT-115 (covers commands.go): the `--preset` flag's
no-value case gains defined behavior. Update FEAT-115 in the same change.

## Acceptance Criteria

- [x] `spec init --preset` (no name) prints the preset list and exits 0
      without initializing the repository
- [x] Listing works in a directory with no `.spec/` (built-ins + global
      presets at minimum)
- [x] `spec init --preset <name>` and `--preset=<name>` are unchanged
- [x] Init help text reflects the bare-flag behavior
- [x] FEAT-115 updated

## Outcome

`spec init --preset` (last argument) now prints the preset list and exits
without initializing. Listing extracted into `listPresets(out, root)` in
preset.go; an empty root skips repo presets so it works before a repo
exists. `--preset` followed by another flag errors with
`--preset needs a name (bare --preset lists presets)`. Help block updated;
FEAT-115 gained requirement (h).
