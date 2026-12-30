---
created: 2026-12-30
id: TASK-041
kind: bug
status: draft
title: Windows CI: global skill sync reports issues in test fixtures
type: task
---

# Windows CI: global skill sync reports issues in test fixtures

## Problem

`go test ./...` fails on `windows-latest` across nearly every package with
`N global skill issue(s); see findings above`. The error comes from
`reconcileGlobalSkills` during `cmdskill.Initialize` inside the shared test
fixtures (`repofixture.Setup`, cmdskill `setup()`), but fixtures pass
`io.Discard` as the output writer, so the actual FAIL findings never reach
the test log.

The Windows run also shows a path-form mismatch
(`C:\Users\runneradmin\...` vs `C:\Users\RUNNER~1\...`), suggesting 8.3
short-name vs long-name canonicalization differences under GitHub's Windows
runners.

## Plan

1. Capture `Initialize` output in the shared fixtures and include it in the
   failure message so CI logs show the real findings.
2. Push a diagnostic branch, read the Windows CI findings, identify the
   root cause (likely `canonicalSkillDir`/`EvalSymlinks` vs 8.3 temp paths or
   symlink privilege fallback).
3. Fix the root cause in `internal/cmdskill` so global skill sync is
   Windows-correct, keeping the fixture capture as a permanent diagnostic
   improvement.

## Spec Impact

Spec-neutral test-infrastructure change plus a bug fix in skill
reconciliation; no living-spec behavior change expected. If the fix changes
observable `spec skill`/`spec sync` behavior, update the covering spec in the
same change.

## Acceptance Criteria

- [ ] `go test ./...` passes on `windows-latest` in CI.
- [ ] Fixture init failures include the skill-sync findings in test output.

## Outcome

TODO: record what changed when the task is done.
