---
commit: d50354f31a482b6107ab406c679b4811aa7e1704
completed: 2026-12-04
created: 2026-12-04
id: TASK-007
kind: bug
status: implemented
title: Check the configured push destination for spec coverage
type: task
---

# Check the configured push destination for spec coverage

## Problem

The commit warning promises a push will fail before checking the whole update.
A redirected push can also check coverage against the source branch upstream.

## Plan

1. Make the commit warning conditional on the push range.
2. Resolve the configured destination branch for coverage.
3. Test both a rejected and an allowed redirected push.

## Spec Impact

Update FEAT-036, FEAT-037, FEAT-038, and FEAT-042 to describe the warning
and coverage range.

## Acceptance Criteria

- [x] A spec already on the destination cannot cover an incoming code-only commit.
- [x] A redirected update that includes a spec change passes coverage.
- [x] Commit advice does not report a block in advance.

## Outcome

Commit advice is conditional. The coverage gate uses the configured
destination tracking ref for redirected branch pushes. An integration test
checks refusal without coverage and success once a spec update is included.
