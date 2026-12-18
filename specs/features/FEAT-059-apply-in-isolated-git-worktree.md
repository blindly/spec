---
covers: [internal/cmdspec/apply.go, internal/cmdspec/worktree.go, internal/cmdspec/apply_test.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, internal/git/worktree.go]
created: 2026-12-03
id: FEAT-059
status: implemented
title: Apply in isolated git worktree
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Apply in isolated git worktree

## Summary

`spec apply --worktree <id>` runs one explicitly named apply target in a
temporary detached git worktree. Only a successful agent change is patched
back into the main working tree.

## Motivation

The configured agent may run with broad filesystem permissions. A worktree
run contains exploratory edits, failed attempts, and unrelated churn until
the task proves successful, reducing the risk of partially applied changes.

## Requirements

Addresses: REQ-004, REQ-005, REQ-006

## Design

- `--worktree` requires exactly one explicit project, feature, or task id.
  It is incompatible with bare apply, `--print`, and multiple targets.
- The repository must be a clean git work tree; otherwise apply refuses
  before starting the agent. The worktree run uses the implementation
  agent settings and the subsequent drift review uses the base agent
  settings (FEAT-068).
- Spec creates a temporary detached worktree at `HEAD`, runs any configured
  pre-apply skill hooks there, constructs the normal apply prompt from the
  refreshed spec, and removes the worktree afterward. If worktree creation
  fails partway through, spec removes the temporary path and its registration.
- Outcome is judged in the temporary worktree by the existing rules: the
  target must reach `implemented`, and configured verification must pass
  there unless `--no-verify` is supplied.
- On success, spec stages the temporary worktree's changes, extracts the
  aggregate diff against the original `HEAD`, and applies it to the main
  working tree before running the normal coverage/drift review. This diff
  combines committed and uncommitted agent changes, including binary patches
  and file modes. The agent's commits stay outside the main branch history.
- On agent failure, verification failure, patch failure, or an unmodified
  target, no temporary edits are applied. The temporary worktree is always
  removed.
- `--force`, `--no-verify`, and `--no-review` retain their existing
  semantics.

## Acceptance Criteria

- [x] `spec apply --worktree TASK-001` leaves no main-tree changes when the
      fake agent modifies code but does not implement the task.
- [x] A successful fake-agent worktree run applies the agent's file and spec
      changes to the main tree and reports implemented.
- [x] Verification runs in the temporary worktree, not the main tree.
- [x] Dirty repositories, missing git, bare apply, `--print`, and multiple
      ids are refused before an agent starts.
- [x] Temporary worktrees are removed after both success and failure.
