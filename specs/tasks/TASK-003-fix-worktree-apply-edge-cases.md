---
covers: [worktree.go, internal/git/worktree.go]
created: 2026-12-03
id: TASK-003
kind: bug
status: implemented
title: Fix worktree apply edge cases
type: task
---

# Fix worktree apply edge cases

## Problem

`spec apply --worktree` assumes the agent leaves all changes uncommitted in
the temporary worktree. If the agent commits its work there, the target can
validly reach `implemented`, but `git diff --cached` is empty relative to the
new HEAD and the successful work is discarded with the misleading error that
the agent changed no files.

A failed `git worktree add` can also return before cleanup is registered,
potentially leaving a temporary directory or stale worktree metadata.

## Plan

1. Add a test where the fake worktree agent commits a file change and the
   target status update.
2. Capture the base commit when creating the temporary worktree.
3. Build the imported patch from the final worktree relative to that base so
   committed and uncommitted agent changes are flattened into one patch.
4. Add a clear regression test for the committed-agent path.
5. Clean up the temporary path and any worktree metadata if
   `git worktree add` fails.
6. Update FEAT-059 to document that agent commits in the temporary worktree
   are flattened into the main-tree patch.

## Spec Impact

Behavior-correcting fix. Update FEAT-059 in the same change to state that the
worktree may contain committed and uncommitted agent changes, and that only
the aggregate diff relative to the original HEAD is imported. No new
requirement is expected.

## Acceptance Criteria

- [x] A worktree agent that commits its changes still produces a patch that
      is imported into the main tree after successful verification.
- [x] Uncommitted and committed changes are handled consistently.
- [x] A failed `git worktree add` leaves no temporary directory or registered
      worktree behind.
- [x] Existing failed-apply isolation remains unchanged.
- [x] FEAT-059 describes the committed-agent behavior.

## Outcome

Worktree apply captures the original HEAD and imports the aggregate verified
diff, including committed and uncommitted agent changes. Failed worktree
creation removes the temporary directory and Git registration. Regression
tests cover committed-only and mixed edits, failed creation, and failed-apply
isolation.
