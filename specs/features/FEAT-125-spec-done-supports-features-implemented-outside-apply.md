---
covers: [internal/cmdspec/done.go, internal/cmdspec/done_test.go, internal/cmdspec/task_test.go, internal/cmddoc/help.go, completion_test.go, README.md]
created: 2026-12-23
id: FEAT-125
status: implemented
title: spec done supports features implemented outside apply
type: feature
---

# spec done supports features implemented outside apply

## Summary

Extend `spec done` (FEAT-057) to accept feature specs in addition to tasks, so feature work completed outside `spec apply` can be marked `implemented` with the same completion metadata (`completed`, `commit`, `result`, Outcome section) instead of requiring a hand-edit of frontmatter. Projects and ADRs remain ineligible: projects are living documents and ADRs record decisions, neither of which "completes."

## Motivation

`spec done` is the documented escape hatch for work finished outside `spec apply`, but it rejects anything that isn't a task. A feature implemented by hand — or applied with reviews skipped — has no blessed path to `status: implemented`; the only option is editing frontmatter, which loses the completion metadata `done` records and bypasses every gate silently. Features deserve the same bookkeeping command tasks already have.

## Requirements

This feature does not claim an existing project REQ. It extends the behavior introduced by FEAT-057; it must not change `spec done`'s semantics for tasks.

## Design

- `spec done <id>...` accepts non-archived specs of type `task` or `feature` that are not already implemented and whose status is not a done-status (same eligibility rules as tasks today). Projects, ADRs, and ideas are rejected with a clear per-id diagnostic; mixed id lists mark what they can and report failures, matching current behavior.
- All existing `done` mechanics apply unchanged to features: `status: implemented`, `completed: <today>`, `commit: <HEAD>` when available, `result`/`--result` stored in frontmatter and the `## Outcome` section (created when absent, replaced when present).
- `--verify` runs the full `verify:` list before marking anything done, for features exactly as for tasks.
- When marking a feature implemented, `spec done` warns (without blocking) if the spec has unchecked acceptance criteria, since features implemented outside apply never went through the acceptance review that normally checks them. The existing `spec check` lint for implemented specs with unchecked criteria remains the durable signal.
- `spec done` remains bookkeeping, not a gate: it runs no hooks, no acceptance review, and no spec-ready check — the operator running it is the approval. It does not require `accepted` status; any non-done status may be marked.
- Update usage text (`spec done [--verify] [--result <text>] <id>...`), command help, and README to reflect task-or-feature scope.

## Acceptance Criteria

- [x] `spec done FEAT-xxx` marks a non-archived, non-implemented feature `implemented` and records `completed`/`commit`/`result` metadata identically to tasks.
- [x] `spec done` on a project or ADR fails with a per-id diagnostic and does not change it; tasks behave exactly as before.
- [x] `--result` writes/replaces the feature's `## Outcome` section preserving following sections and fenced code.
- [x] `--verify` failure marks nothing done, for feature ids as for task ids.
- [x] Marking a feature with unchecked acceptance criteria prints a warning but still succeeds.
- [x] Help, usage errors, and README describe the task-or-feature scope.
- [x] Tests cover feature success, project/ADR rejection, mixed id lists, outcome-section handling, verify gating, and the unchecked-criteria warning. Existing task-done behavior is unchanged.
