---
commit: a19b29666a62381e318dba0ecdd3ee782f829613
completed: 2026-12-10
created: 2026-12-10
id: TASK-019
kind: bug
result: spec review now persists concise scope-named reports under .spec/tmp, keeps stdout to scope/path/verdict, and covers the behavior with regression tests
status: implemented
title: spec review output is not persisted for harness consumption
type: task
---

# spec review output is not persisted for harness consumption

## Problem

`spec review` sends the reviewer's full findings to stdout. In an agent or
CI harness that output is captured directly into the caller's context or log,
where a long review is expensive, difficult to hand to another harness, and
mixed with the command's scope summary. There is no durable artifact the
caller can pass to a follow-up implementation agent, attach to automation,
or inspect after the command exits.

The review needs a file handoff: the complete reviewer output should be
written beneath `.spec/tmp/`, while stdout stays concise and names the
artifact. The artifact is transient handoff state, not source material, so
it must not dirty `git status` or become input to later reviews.

## Plan

1. Extend review regression coverage before changing behavior: require a
   completed review to write a report under `.spec/tmp/`, require stdout to
   name the report without echoing the full reviewer output, and require the
   temporary report location to be git-ignored.
2. Write each completed review report atomically beneath `.spec/tmp/`. Use a
   deterministic scope-based markdown filename derived from the selected
   spec IDs (for example `REVIEW_FEAT-123.md`, with multiple IDs joined in
   sorted order), overwrite the prior report for the same scope, and include
   the scope metadata plus the reviewer output verbatim.
3. Keep stdout useful but concise: retain the scope summary, add the report
   path, and print the parsed verdict rather than the full findings. Keep
   stderr warnings and the existing 0/1/2 exit-code contract unchanged.
4. Ensure `.spec/tmp/` is self-ignoring when the report directory is created
   so reports do not appear as untracked files. Treat failure to persist the
   report as an operational failure rather than silently losing the handoff.
5. Update FEAT-086, README/help output, and the spec skill so the
   documented output contract matches the file-handoff behavior. No new
   command-line flags are introduced, so shell completion needs no change.

## Spec Impact

Behavior-changing bug fix. Update FEAT-086, which currently requires the
review findings to be printed verbatim after the scope summary. The change
preserves the review's advisory nature and exit-code contract but replaces
stdout-as-the-only-artifact with a persisted report and concise terminal
output.

## Acceptance Criteria

- [x] A completed `spec review` writes an atomically persisted markdown
      report under `.spec/tmp/` whose filename is deterministic for the
      selected spec scope, using a bounded digest form when the full scope
      would exceed common filename limits.
- [x] The report contains the review scope metadata and the reviewer output
      verbatim, including the final verdict line.
- [x] Stdout names the report path and verdict but does not echo the full
      reviewer findings.
- [x] Generated review reports and the `.spec/tmp/` bookkeeping needed to
      ignore them do not appear as untracked working-tree changes.
- [x] Failure to create or write the report is exit 2; the existing clean=0,
      findings=1, operational-failure=2 contract is otherwise unchanged.
- [x] Regression tests cover artifact naming/content, concise stdout,
      git-ignore behavior, overwrite behavior for the same scope, broad-scope
      filename bounding, write failure, and verdict exit codes.
- [x] FEAT-086, user-facing help/README, and the spec skill document the
      persisted report behavior; shell completion remains accurate with no
      new flags.

## Outcome

`spec review` now persists concise scope-named reports under `.spec/tmp`,
keeps stdout to scope/path/verdict, and covers the behavior with regression
tests.
