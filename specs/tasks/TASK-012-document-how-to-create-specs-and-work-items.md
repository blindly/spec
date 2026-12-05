---
commit: 9442617140dc2f1b0fe36e7e303e2365361667a4
completed: 2026-12-05
created: 2026-12-05
id: TASK-012
kind: chore
status: implemented
title: Document how to create specs and work items
type: task
---

# Document how to create specs and work items

## Problem

Agents in other repositories can miss the spec creation workflow.

## Plan

1. Add creation examples to the short command help.
2. Link to that help from agent instructions and the README.

## Spec Impact

Spec-neutral documentation change. Existing commands and validation rules
apply.

## Acceptance Criteria

- [x] Short help covers features, fixes, chores, decisions, and ideas.
- [x] Agent instructions point to the short help.

## Outcome

Added a creation guide to spec help new and entry points in the README
and agent instructions. The help and skill clarify that the creation command
uses built-in templates and repo overrides are optional.
