---
commit: c23826e5d17d98a29cb80fd33166594c7eb6f8db
completed: 2026-12-07
created: 2026-12-07
id: TASK-014
kind: bug
result: matching copied skill installs are valid fallback installs; checks accept them while sync still upgrades to links when possible
status: implemented
title: copied skill installs are reported as upgradeable forever
type: task
---

# copied skill installs are reported as upgradeable forever

## Problem

`spec sync` deliberately falls back to copying a skill install when a
symlink cannot be created (notably on Windows without symlink privileges).
The copied payload is exact and current, but `spec check` still warns that
`spec sync` will upgrade it to a link. On systems where linking is not
permitted, following that advice reproduces the same copy and the warning
returns forever. `spec skill check` likewise treats a matching repo-scope
copy as not current while global-scope copies are already accepted.

A matching copy is not stale guidance: it is byte-for-byte the resolved
source. Links remain preferable because later source edits are visible
without another sync, but copy fallback is a supported install form, not a
problem state. Once the source diverges, the existing `stale` failure still
applies.

## Plan

1. Add regression coverage showing that an exact copied repo-scope install
   does not fail `spec skill check` and does not warn in `spec check`.
2. Keep `copied` as a distinct display/status value so `spec sync` can
   opportunistically upgrade copies to links where linking works.
3. Remove copied-but-current from warning/failure paths; retain `stale`
   and `missing` failures unchanged.
4. Update FEAT-030 so the living spec describes copies as valid fallback
   installs and links as an optimization.

## Spec Impact

Behavior-correcting fix. Update FEAT-030: exact copies are valid fallback
installs, while links remain the preferred form and `spec sync` upgrades
them opportunistically. No new requirement is expected.

## Acceptance Criteria

- [x] An exact copied repo-scope install does not make `spec skill check`
      fail.
- [x] `spec check` emits no copied-install warning for an exact copy.
- [x] `spec sync` still upgrades an exact copy to a link when symlink
      creation succeeds.
- [x] Differing copies remain `stale` failures and missing installs remain
      failures.
- [x] FEAT-030 accurately describes copy fallback semantics.

## Outcome

Matching copied skill installs are valid fallback installs. Checks accept
them, while `spec sync` still upgrades them to links when possible.
