---
commit: d11a7c4302de904b53bf6a4ff2203914428a68dc
completed: 2026-12-11
created: 2026-12-10
id: TASK-022
kind: bug
result: Compacted human spec-diff coverage lists and long updated-covering annotations at the shared-file threshold while preserving complete JSON arrays and correlation visibility.
status: implemented
title: compact shared coverage in spec diff
type: task
---

# compact shared coverage in spec diff

## Problem

`spec diff` promises compact human output, but files covered by many specs
produce unreadable lines. In this repository, shared files such as
`README.md`, `help.go`, `main.go`, `completion.go`, and the bundled skill can
be covered by dozens of features. Printing every covering ID makes the
report harder to scan precisely where orientation is most needed.

Drift detection already recognizes this problem: `sharedFileCoverers` treats
files covered by five or more specs as shared plumbing because exhaustive
coverage lists are low-signal. `spec diff` does not apply that lesson.

## Plan

1. Add regression coverage with a file covered by at least
   `sharedFileCoverers` governing specs and verify the human report is
   bounded and deterministic.
2. In human output, collapse governing-spec lists at or above the shared
   coverage threshold. Prefer a count-oriented form such as
   `N governing specs (shared coverage)` rather than an arbitrary truncated
   prefix that implies those IDs are more important than the hidden ones.
3. Apply equivalent compaction to large execution-coverage lists if they can
   occur, while keeping ordinary small lists explicit.
4. Keep full coverage IDs in JSON unchanged; compaction is a human-output
   presentation concern only.
5. Update FEAT-096's compact-output design and acceptance coverage so the
   living spec matches the behavior.

## Spec Impact

Behavioral output bug fix. Update FEAT-096, which owns `spec diff` output.
FEAT-012 already owns the meaning of `sharedFileCoverers`; reuse it without
changing drift behavior.

## Acceptance Criteria

- [x] Human output never prints an unbounded governing-spec list for a file
      covered by at least `sharedFileCoverers` specs, including the updated
      covering-spec correlation annotation.
- [x] Collapsed output states the number of governing specs and identifies
      the list as shared coverage in deterministic wording.
- [x] Files below the shared threshold continue to print every covering ID.
- [x] JSON output retains complete `covering_specs` and `execution_specs`
      arrays with no truncation or loss.
- [x] Coverage classification, uncovered detection, readiness, exit status,
      and patch output are unchanged.
- [x] FEAT-096 documents the presentation rule, and regression tests cover
      threshold-boundary behavior, deterministic ordering/wrapping, JSON
      preservation, and execution-coverage compaction where applicable.

## Outcome

Compacted human spec-diff coverage lists and long updated-covering annotations at the shared-file threshold while preserving complete JSON arrays and correlation visibility.
