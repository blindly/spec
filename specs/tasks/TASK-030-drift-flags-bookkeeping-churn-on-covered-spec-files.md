---
created: 2026-12-16
id: TASK-030
kind: bug
status: implemented
title: drift flags bookkeeping churn on covered spec files
type: task
---

# drift flags bookkeeping churn on covered spec files

## Problem

`Drift`'s covered-file loops count any commit touching a covered file. When
the covered file is itself a spec under `specs/`, bookkeeping-only edits —
`covers:` line churn and `verified:` stamp rewrites — flag the covering spec
as stale even though nothing it describes changed. `spec verified` on one
spec can therefore make another spec perpetually stale; reviewers check it,
find it accurate, and the next stamp reflags it.

## Plan

1. Add a "prose change" classification beside the existing content-change
   map in `internal/git/drift.go`: a commit/dirty diff counts as changing a
   spec file only when it touches lines other than `covers:`/`verified:`
   bookkeeping. Populate it from the same patch/diff calls; map misses stay
   conservative (unknown = changed).
2. In `Drift`'s covered-file loops (committed and uncommitted), require the
   prose classification for covered files under `specs/`. Other covered
   files are unaffected; checkpoint semantics are unchanged (`verified:`
   stamps still anchor a spec's own checkpoint).
3. Cover with tests: `verified:`/`covers:`-only commits to a covered spec do
   not flag the covering spec; a body change does; uncommitted bookkeeping
   edits do not.
4. Update FEAT-012's bookkeeping rule to cover the covered-file direction.

## Spec Impact

Not spec-neutral: updates FEAT-012 (Detect spec drift) — extends the
bookkeeping exemption to covered spec files.

## Acceptance Criteria

- [x] Commits touching only `covers:`/`verified:` lines of a covered spec
      file do not flag the covering spec as stale.
- [x] A prose change to a covered spec file still flags the covering spec.
- [x] Uncommitted bookkeeping-only edits to a covered spec file do not flag.
- [x] A spec's own checkpoint behavior is unchanged: `verified:` stamps
      still move the checkpoint and covers-only edits still do not.
- [x] FEAT-012 documents the covered-file bookkeeping exemption.

## Outcome

Done. `SpecPatchChanges` now shares a parameterized helper; `SpecProseChanges` additionally exempts `verified:` lines. `Repo` keeps specProse/dirtySpecProse maps populated from the existing patch log and working-tree diff. `Drift`'s covered-file loops skip covered spec files whose change is bookkeeping-only (coveredChange/coveredDirtyChange). Checkpoint semantics unchanged. Covered by TestDriftIgnoresBookkeepingOnCoveredSpec; FEAT-012 updated.
