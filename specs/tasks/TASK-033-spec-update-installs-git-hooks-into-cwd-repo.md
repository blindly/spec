---
created: 2026-12-16
id: TASK-033
kind: bug
status: implemented
title: spec update installs git hooks into cwd repo
type: task
---

# spec update installs git hooks into cwd repo

## Problem

`spec update` ends by running `spec sync` in whatever repo the cwd
happens to be in. That sync materializes the resolved git-hook set —
so updating the binary can write `pre-commit`, `commit-msg`, and
`pre-push` into an unrelated repo's `.git/hooks/` purely because of
where the command was run. Hooks are thin trampolines that exec `spec`
from PATH, so installed hooks already pick up the new binary
everywhere; the eager hook write isn't needed for update correctness.
Missing/outdated hooks are surfaced per-repo by `spec check` and
`spec status`, and installed by `spec sync`, `spec sync --all-repos`,
or `spec init`.

## Plan

1. Add `--no-hooks` to `spec sync`: skills, pointers, and ignores sync
   as usual; the resolved git-hook set is left untouched.
2. Thread a `hooks` flag through `runRepoSync` → `syncSkills` →
   `ensureSpecHooks`; all existing callers keep installing hooks.
3. `spec update`'s post-update repo resync invokes
   `spec sync --no-hooks`, so the update refreshes the cwd repo's
   skill/pointer state without writing hooks into it. `spec sync
   --global` and completion regeneration are unchanged.

## Spec Impact

Updates FEAT-031 (post-update resync skips hook installation) and
FEAT-036 (`spec update` no longer installs/refreshs hooks; sync/init
remain the hook installers). FEAT-053 documents the new `--no-hooks`
flag on `spec sync`.

## Acceptance Criteria

- [x] `spec update`'s repo resync no longer installs or refreshes git
  hooks in the cwd repo; skill and pointer sync still run
- [x] `spec sync --no-hooks` performs the full repo sync minus hook
  writes; `spec sync` unchanged otherwise
- [x] Tests cover both

## Outcome

`syncSkills` and `runRepoSync` take a `hooks` flag; `cmdSync` parses
`--no-hooks` (also honored under `--all-repos`). `resyncAfterUpdate`
appends `--no-hooks` to the repo sync it re-execs, so `spec update`
never writes `.git/hooks/` — global sync and completion regen are
unchanged. FEAT-031/036/053 updated; `TestPostUpdateResyncSkipsHooks`
covers the flag end-to-end.
