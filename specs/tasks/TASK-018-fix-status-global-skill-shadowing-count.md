---
created: 2026-12-10
id: TASK-018
kind: bug
status: implemented
title: Fix status global skill shadowing count
type: task
---

# Fix status global skill shadowing count

## Problem

`spec status` can report stale/missing skill installs when both `spec check`
and `spec skill` agree every install is current. The reproduction is a repo
that owns `.spec/skills/<name>` while the same name is also enabled in the
global `skills:` list.

For that overlapping name, `spec status` selects the user-level install
targets but still resolves the source with repo-scope shadowing. It therefore
expects a user-level symlink to point into the current repo. The correct
global install points at the library source instead, so each user-level target
is counted as non-current. In the Orbit reproduction, `orbit-files` and
`orbit-share` each appear in three global agent dirs, producing a false
`6 stale/missing` count.

The same overlap also means the repo-scope install can escape audit entirely:
the row is classified as global-scope, so only user-level targets are checked.
FEAT-026 and FEAT-045 already establish scope-dependent resolution: repo-owned
skills shadow the library at repo scope only, while user-level installs always
resolve against the library or embedded managed source.

## Plan

1. Add a focused regression test with a same-named repo-owned skill and
   globally enabled library skill. Give the repo and library sources different
   contents so scope-dependent resolution is observable.
2. Install or link the repo target against the repo source and the user-level
   targets against the library source, then assert `spec status` reports no
   stale/missing count.
3. Change the status summary to evaluate repo-scope and global-scope installs
   independently, using `resolveSkill` for repo targets and
   `resolveGlobalSkill` for user-level targets.
4. Cover missing or stale installs on each side of the overlap so both scopes
   remain audited instead of one hiding the other.
5. Keep the existing one-line aggregate output shape; this is a counting and
   resolution fix, not a UI redesign.

## Spec Impact

Behavior-correcting fix. FEAT-026 and FEAT-045 already require
scope-dependent skill resolution; update FEAT-026's `spec status` bullet in
the implementation change to make explicit that a name present in both scopes
is audited in both scopes, each against that scope's source. No new
requirement is expected.

## Acceptance Criteria

- [x] A repo-owned skill shadowing a globally enabled library skill does not
      produce stale/missing status counts when both repo-scope and
      global-scope installs are current.
- [x] Global user-level installs are compared with the global library or
      embedded managed source, never with a same-named repo-owned source.
- [x] Repo-target installs of an overlapping name are still compared with the
      repo-owned source, so one scope does not hide drift in the other.
- [x] Missing or stale installs in either scope are reflected in the aggregate
      stale/missing count.
- [x] `spec skill`, `spec check --repo`, and `spec check --global` retain
      their existing scope behavior.
- [x] Focused regression tests cover the overlapping-source case and the
      independent per-scope failure cases.

## Outcome

Implemented. `spec status` now audits repo-scope and global-scope installs
independently for overlapping skill names: repository targets resolve through
`resolveSkill`, while user-level targets resolve through `resolveGlobalSkill`.
Matching copied installs count as current, consistent with `spec skill` and
`spec check`.

Regression tests cover a same-named repo/global skill whose correct installs
differ by scope, a missing repo-scope install, and a stale global-scope
install. FEAT-026 now explicitly documents the independent dual-scope audit.
The original Orbit reproduction reports `Skills: 7 managed, 2 local, 10
available` with no stale/missing suffix under the fixed binary.
