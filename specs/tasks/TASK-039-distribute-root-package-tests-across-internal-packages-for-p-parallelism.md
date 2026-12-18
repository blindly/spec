---
created: 2026-12-18
id: TASK-039
kind: chore
status: draft
title: distribute root-package tests across internal packages for -p parallelism
type: task
---

# distribute root-package tests across internal packages for -p parallelism

## Problem

`go test ./...` takes ~9min wall-clock because all 63 test files (641
tests) live in package `spec` and run fully serially — `t.Parallel` is
unusable (tests mutate process state via `t.Setenv`/`os.Chdir`), so the
only lever is `go test -p` package parallelism. FEAT-111 already split
non-test code into `internal/*`; the tests never followed. Measured in
TASK-038: summed test elapsed 469s ≈ the whole 478s package wall.

## Plan

1. Promote shared test scaffolding in `internal/testutil` (setupRepo,
   setHome, fake-agent writers, repo builders) as needed — most helpers
   already delegate there.
2. Move test files into the packages that own the code under test
   (`internal/agent`, `internal/config`, `internal/skills`, …) or into a
   small number of coherent `package spec_test`-style groupings where a
   test exercises command-level wiring across the root package.
3. Keep root-package tests for genuinely cross-cutting command behavior;
   the goal is several test binaries, not a specific count.
4. Verify `go test ./...` wall-clock drops materially (target < ~3min on
   typical hardware) with no loss of coverage.

## Spec Impact

Spec-neutral: test placement and runtime only — no behavior change. If
test moves reveal missing exported helpers, that stays internal.

## Acceptance Criteria

- [ ] `go test ./...` runs in < ~3min wall-clock (from ~9min) on the same
  machine, with all tests still running (no drops).
- [ ] `spec verify` and `pre_commit` checks still pass unchanged.
- [ ] Root package retains only tests needing command-level wiring.

## Outcome

To be recorded when the task completes.
