---
commit: 9442617140dc2f1b0fe36e7e303e2365361667a4
completed: 2026-12-05
covers: [.spec/config.yml, .spec/skills/spec-ready/SKILL.md, .spec/skills/spec-ready/pre-invoke.py]
created: 2026-12-05
id: TASK-011
kind: chore
result: Added and enabled a read-only spec-ready pre-apply gate; direct success and failure exercises passed.
status: implemented
title: Add pre-apply spec readiness gate
type: task
---

# Add pre-apply spec readiness gate

## Problem

`spec apply` already operates on selected specs and refuses unresolved
template placeholders, but this repository has no deterministic pre-agent
gate that checks whether the selected work is implementation-ready by this
repository's stricter standards. A repo-local pre-apply hook can fail before
an implementation agent starts when a target spec is missing, malformed, or
still just a template.

The hook should enforce readiness; it should not create or rewrite specs.
Automatic generation would produce empty specs merely to satisfy the gate.

## Plan

1. Add a repo-owned `spec-ready` skill under `.spec/skills/spec-ready/`.
2. Implement `pre-invoke.py` as a deterministic standard-library Python
   script using `SPEC_REPO_ROOT` and `SPEC_APPLY_TARGETS`.
3. Require every target to correspond to a live, unarchived spec; reject
   unresolved template placeholder lines in the target.
4. Require feature targets to declare acceptance criteria and `covers:`;
   require task targets to include Spec Impact. Run `spec validate` as the
   canonical repository validation.
5. Enable the hook with `pre_apply_skills: [spec-ready]` in `.spec/config.yml`.
6. Exercise success and failure paths directly, then run repository
   verification.

## Spec Impact

Spec-neutral for the shipped CLI. This task only configures and uses the
pre-apply hook extension point already specified by FEAT-065; no PROJ/FEAT
behavior changes. The hook is repository workflow automation, so this task
is the governing record.

## Acceptance Criteria

- [x] `.spec/skills/spec-ready/pre-invoke.py` exists and uses only Python's
      standard library.
- [x] The hook reads targets from `SPEC_APPLY_TARGETS` and resolves spec
      files below `SPEC_REPO_ROOT`, excluding archived specs.
- [x] The hook exits nonzero before agent execution when a target is
      missing, has unresolved template placeholders, lacks required
      type-specific readiness content, or when `spec validate` fails.
- [x] The hook does not create or modify specs or implementation files.
- [x] `.spec/config.yml` enables `pre_apply_skills: [spec-ready]`.
- [x] Direct failure-path and success-path exercises pass, and repository
      verification passes.

## Outcome

Added and enabled a read-only spec-ready pre-apply gate; direct success and failure exercises passed.
