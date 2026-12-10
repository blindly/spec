---
commit: 47e7fe57263dab72e3b0429a5cdb344191cbb790
completed: 2026-12-10
created: 2026-12-10
id: TASK-020
kind: chore
result: skill teaches the spec commit/push workflow and review handoff lifecycle; successful spec commit now removes transient review reports with regression coverage
status: implemented
title: teach spec skill commit and review artifact workflow
type: task
---

# teach spec skill commit and review artifact workflow

## Problem

The managed `spec` skill is the operational guidance agents actually read,
but two workflow expectations are not explicit enough:

1. In a spec-managed repository, agents must not mutate git state with raw
   `git add`, `git commit`, or `git push` commands. `spec commit` and
   `spec push` own those mutations because they run the repo's checks,
   version stamping, coverage attestations, and hook-equivalent gates.
2. `spec review` reports are temporary handoff artifacts under `.spec/tmp/`.
   Agents need to pass the report file to follow-up harnesses, keep it until
   the findings are consumed, and understand that a successful `spec commit`
   removes pending `REVIEW_*.md` files automatically so stale findings are
   not reused.

## Plan

1. Add regression coverage that the embedded spec skill carries the raw-git
   mutation prohibition and the review-report cleanup lifecycle.
2. Update the skill's commit/push workflow to forbid raw git mutation
   commands in spec-managed repos, name `spec commit`/`spec push` as the
   supported interfaces, and clarify that read-only git inspection is still
   legitimate.
3. Update the skill's review guidance to explain the `.spec/tmp/` handoff,
   re-review loop, automatic cleanup after successful commit, and manual
   removal only for abandoned review work.
4. Update FEAT-037 and FEAT-086, which govern the commit and review skill
   guidance, alongside FEAT-095's automatic cleanup behavior.
5. Refresh the VERSION stamp because the embedded skill payload changes,
   rebuild and sync the managed skill, then run verification.

## Spec Impact

Agent-operational guidance change plus the FEAT-095 commit-cleanup behavior.
Update FEAT-037 for the commit/push interface and cleanup behavior, FEAT-086
for the review artifact lifecycle, and REQ-029 for the boundary between
configured repository cleanup and deterministic spec-owned transient artifact
retirement.

## Acceptance Criteria

- [x] The embedded spec skill explicitly forbids raw `git add`,
      `git commit`, and `git push` mutations in spec-managed repositories,
      directs agents to `spec commit`/`spec push`, and clarifies that
      read-only git inspection is legitimate.
- [x] The embedded spec skill explains that review reports live under
      `.spec/tmp/`, should be passed as files to follow-up harnesses, and
      are removed automatically by a successful `spec commit`; manual removal
      is only for abandoned review work.
- [x] FEAT-037, FEAT-086, FEAT-095, and REQ-029 describe the updated
      guidance and behavior.
- [x] Regression tests assert the skill contains the operational rules.
- [x] The embedded payload VERSION stamp is refreshed, managed skill installs
      are synced, and repository verification passes.

## Outcome

skill teaches the spec commit/push workflow and review handoff lifecycle; successful spec commit now removes transient review reports with regression coverage
