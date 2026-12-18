---
commit: 3d97d53331327c16ef760d3ed95e729104488b13
completed: 2026-12-18
created: 2026-12-18
id: TASK-038
kind: investigation
status: implemented
title: "test suite is wall-clock bound: 9min for 37s CPU"
type: task
---

# test suite is wall-clock bound: 9min for 37s CPU

## Problem

`go test ./...` takes ~9 minutes wall-clock but only ~37s of CPU
(`real 8m58s, user 0m37s, sys 0m29s` measured 2026-12-18). The suite is
dominated by sleeps/timeouts/serialization, not computation. Because
`verify:` runs it on every `spec apply` — and the agent self-check plus the
independent apply gate run it twice per flow — a single `spec flow` pays
close to 20 minutes of test time. This is now the dominant cost of the
spec lifecycle.

Go's test cache does work (a quiet-tree `go test .` re-ran in 6.9s), but
pipeline runs defeat it: `skills/spec/SKILL.md` is a build input via
`//go:embed` (templates.go:215), so any apply touching embedded skills
invalidates the root package's cache, and spec/status/report writes
between the two verify runs may invalidate tests that read repo state.
Caching cannot fix the wall-clock problem anyway — it only helps when
inputs are identical.

## Plan

1. Profile which tests dominate wall-clock: `go test -json . | jq` or
   `-v` elapsed per test; also check `-p`/`-parallel` serialization
   across packages (the root package is the ~480s outlier; internal
   packages are sub-second).
2. Classify the slow tests: real `time.Sleep` calls, fake-agent/subprocess
   timeouts, sequential port/resource contention, or linear filesystem
   walks over the repo's ~176 specs.
3. Recommend the cheapest large win first — e.g. shorten/back off sleeps,
   raise `-parallel`, split the mega-package, or use testutil fakes
   instead of real waits — with a measurable before/after.
4. Separately note whether `//go:embed` invalidation can be narrowed
   (e.g. embedding only hashed manifests) — secondary to runtime.

## Spec Impact

Investigation is spec-neutral — findings may spawn follow-up fix tasks,
each with their own spec impact. If a fix changes verify or test
behavior, the covering spec (likely FEAT-002 for apply outcome/verify)
is updated in that change.

## Acceptance Criteria

- [ ] A ranked list of the top wall-clock offenders with per-test
  elapsed times and root causes (sleep vs subprocess vs contention).
- [ ] At least one concrete recommendation with an estimated runtime
  reduction, filed as a follow-up task if non-trivial.
- [ ] A note on whether embedded-skill edits between agent verify and
  apply verify explain the observed double-9min, and whether it is
  worth fixing.

## Outcome

Profiled `go test -json .` (2026-12-18): 641 top-level tests, summed
elapsed 469s ≈ the full 478s package wall — execution is fully serial.

Root causes, ranked:

1. **Single-package serialization** — all 63 test files live in package
   `spec`; `t.Parallel` is unusable (tests mutate process state via
   `t.Setenv`/`os.Chdir`), so the only parallelism lever is `go test -p`
   across packages. FEAT-111 created `internal/*` packages but left every
   test in root. There is no dominant test (max 8.1s); cost is per-test
   subprocess and repo-setup overhead spread evenly.
2. **Subprocess-heavy fat tail** — top ~20 tests ≈ 90s
   (TestRefineCoverageLifecycle 8.1s, TestAgentClassResolution 7.9s,
   TestApplyDriftReviewAutoApplyConfig 7.4s, TestApplyOutcomes 7.3s);
   they spawn `sh` agent stubs, a few with real `exec sleep N` waits.
3. **Cache invalidation between flow verify runs** — `//go:embed` of the
   skills dirs (templates.go:215) makes SKILL.md a build input; any apply
   editing it forces a full root-package re-run on apply's verify
   (explains FEAT-119's double-9min). Tests chdir into temp repos, so
   spec/status writes do not invalidate; embed edits definitively do.
   Not worth fixing — SKILL.md edits are legitimate input changes and
   re-verification is semantically correct anyway.

Recommendation: distribute root-package tests across `internal/*`
packages (or a few coherent test packages sharing promoted testutil
helpers) so `go test -p` parallelizes across GOMAXPROCS — est. 9min →
~2min on typical hardware. Filed as TASK-039. Secondary win: shave the
~90s subprocess tail with shorter fake-agent timeouts.
