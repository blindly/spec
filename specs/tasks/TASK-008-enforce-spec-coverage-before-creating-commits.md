---
commit: d50354f31a482b6107ab406c679b4811aa7e1704
completed: 2026-12-04
created: 2026-12-04
id: TASK-008
kind: bug
status: implemented
title: Enforce spec coverage before creating commits
type: task
---

# Enforce spec coverage before creating commits

## Problem

Uncovered feature commits can be created and only rejected during push.

## Plan

1. Enforce coverage once the commit message is known, before Git creates the commit.
2. Retain the push gate for commits made without the commit-time check.

## Spec Impact

Update FEAT-036, FEAT-037, FEAT-038, and FEAT-054 for commit-time enforcement.

## Acceptance Criteria

- [x] Both commit entry points reject unattested code changes without a spec update.
- [x] Covered and attested commits still work, and a refused commit leaves HEAD unchanged.

## Outcome

The native commit path and Git commit-message hook now reject uncovered,
unattested changes without updating HEAD. Push coverage remains enforced.
The bundled skill directs agents to update the governing spec before
implementation and check that the resulting diff includes it before committing.
