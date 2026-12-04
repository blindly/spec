---
commit: 23204fb80a8703be858cb3364cbe702b1c303e1b
completed: 2026-12-04
created: 2026-12-04
id: TASK-009
kind: bug
result: Skill lint now accepts display names that differ from the directory while still reporting missing SKILL.md files and descriptions; FEAT-033 documents the corrected contract, and regression coverage passes.
status: implemented
title: Allow skill display names in lint
type: task
---

# Allow skill display names in lint

## Problem

`spec skill` and `spec check` warn when a skill's frontmatter `name:` does
not exactly match its directory name. That treats display metadata as an
identifier. In the SKILL.md format used by agent harnesses, the directory is
the stable identity while `name:` may be a human-readable display label such
as `RACADM CLI`. Valid library skills therefore produce noisy lint notes.

## Plan

1. Remove the directory-name equality check from skill linting.
2. Keep linting for missing `SKILL.md` and missing or empty `description:`.
3. Add regression coverage for a valid display name that differs from the
   skill directory.
4. Update FEAT-033 so the living spec states the corrected lint contract.

## Spec Impact

Behavior-correcting fix. Update FEAT-033, which currently specifies the
incorrect mismatched-`name:` warning. No new requirement is expected; REQ-017
only requires library linting generally.

## Acceptance Criteria

- [x] A skill whose `name:` differs from its directory produces no lint note
      when it has a non-empty `description:`.
- [x] Missing `SKILL.md` and missing `description:` remain non-fatal lint
      findings.
- [x] FEAT-033 accurately describes display-name semantics.

## Outcome

Skill lint now accepts display names that differ from the directory while still reporting missing SKILL.md files and descriptions; FEAT-033 documents the corrected contract, and regression coverage passes.
