---
covers: done.go
created: 2026-12-03
id: TASK-002
kind: bug
status: implemented
title: Fix task completion edge cases
type: task
---

# Fix task completion edge cases

## Problem

`spec done` replaces `## Outcome` by scanning every line that begins with
`## `, including lines inside fenced code blocks. A fenced example containing
`## Outcome` or another apparent heading can cause the wrong section to be
replaced or truncate content after the real Outcome section.

Task `kind` is documented as a single classification, but validation accepts
multiple valid values. An explicitly empty `--kind=` also silently becomes the
default `chore` instead of reporting a usage error.

## Plan

1. Add tests with fenced code blocks containing `## Outcome` and other
   apparent headings before and after the real Outcome section.
2. Make `replaceMarkdownSection` ignore fenced code blocks, matching the
   parser behavior used elsewhere for required sections.
3. Reject tasks with more than one `kind` value during validation.
4. Distinguish an omitted `--kind` from an explicitly empty kind and reject
   the latter.
5. Update FEAT-057 to state that `kind` is singular and Outcome replacement
   is markdown-structure aware.

## Spec Impact

Behavior-correcting fix. Update FEAT-057 in the same change to clarify that
`kind` is a single value and `spec done` must not treat headings inside code
fences as document sections. No new requirement is expected.

## Acceptance Criteria

- [x] `spec done --result` replaces only the real `## Outcome` section.
- [x] Fenced `## Outcome` examples do not become replacement targets.
- [x] Content and fenced blocks after Outcome are preserved.
- [x] `spec validate` rejects multiple task `kind` values.
- [x] `spec new task --kind=` reports a usage error rather than defaulting to
      `chore`.
- [x] FEAT-057 documents the singular `kind` contract.

## Outcome

Outcome replacement now shares fence tracking with required-section validation.
Task validation rejects multiple kinds, and `spec new task` reports an error for
an explicitly empty `--kind`. Regression tests cover these cases, and FEAT-057
documents the corrected behavior. All four repository verification checks
passed.
