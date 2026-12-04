---
commit: 09c3a297cc784506fe7564ee2082237267451cd9
completed: 2026-12-03
created: 2026-12-03
id: TASK-005
kind: bug
status: implemented
title: Keep idea refinement separate from promotion
type: task
---

# Keep idea refinement separate from promotion

## Problem

Terminal refinement prompts for promotion after saving an idea.
Refinement should finish after saving the notes and type suggestion.

## Plan

1. Remove the promotion prompt and stdin dependency from refine.
2. Update the refine documentation and terminal regression test.

## Spec Impact

Update FEAT-009 so promotion is a separate command after refinement.

## Acceptance Criteria

- [x] Terminal and non-terminal refinement save the idea and print the
  separate promotion command without prompting.

## Outcome

Refine saves the suggestion and prints a separate promotion command without
reading stdin. Terminal and non-interactive refinement are covered by tests.
