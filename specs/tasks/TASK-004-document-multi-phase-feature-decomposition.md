---
commit: 3165ce7cfe78435f61a3f8a43ee5945fd3e552bc
completed: 2026-12-03
created: 2026-12-03
id: TASK-004
kind: chore
result: Documented multi-phase feature decomposition in the managed spec skill and
FEAT-055; validated the repo, rebuilt the embedded skill payload, and synced
the user-level managed skill installs.
status: implemented
title: Document multi-phase feature decomposition
type: task
---

# Document multi-phase feature decomposition

## Problem

Agents need explicit guidance for large features implemented in phases.
Without it, they may misuse statuses as progress markers or create a
single feature spec that cannot honestly become `implemented` when only
the first shippable slice exists.

## Plan

1. Add concise multi-phase decomposition guidance to the managed spec
   skill.
2. Update FEAT-055 where it defines the boundary between executable tasks
   and durable feature specifications.
3. Validate the repository and refresh the installed managed skill copy.

## Spec Impact

Update FEAT-055 because it covers `skills/spec/SKILL.md` and defines when
tasks versus feature specs are used. No CLI behavior or project
requirements change.

## Acceptance Criteria

- [x] The managed spec skill explains when phases become separate FEATs,
  when they remain one FEAT, how tasks/dependencies fit, and why statuses
  must not encode partial implementation.
- [x] FEAT-055 reflects the same guidance as living documentation.
- [x] `spec validate` passes.
- [x] The task outcome records the result.

## Outcome

Documented multi-phase feature decomposition in the managed spec skill and FEAT-055; validated the repo, rebuilt the embedded skill payload, and synced the user-level managed skill installs.
