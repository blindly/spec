---
covers: [internal/cmdspec/preapply.go, internal/cmdspec/preapply_test.go, internal/cmdspec/preaccept_test.go, internal/cmdspec/accept.go, main.go, internal/config/config.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, skills/spec-ready/SKILL.md, skills/spec-ready/pre-invoke.py, internal/cmdspec/spec_test.go, internal/cmdspec/placeholders_test.go]
created: 2026-12-07
id: FEAT-082
status: implemented
title: Pre-accept skill hooks
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Pre-accept skill hooks

## Summary

`spec accept` gains an opt-in `pre_accept_skills:` hook list using the same
skill resolution and `pre-invoke.py` execution contract as pre-apply hooks.
Configured hooks run once per accept invocation for the specs that can
transition to `accepted`, before placeholder validation and status writes.
Hook edits are reloaded before acceptance, and hook failure prevents spec
from accepting any target in that invocation.

## Motivation

Pre-apply hooks can prepare workflow-specific specs immediately before
implementation, but that is too late when the prepared form is what a human
or readiness gate should approve. The initial use case is again DAP
blueprint development: a skill may convert a FEAT spec into the CR format
required by the SDD process, and that conversion should happen before the
spec is accepted rather than only before the implementation agent runs.

The conversion and validation rules remain workflow-specific. spec should
provide the same small, opt-in invocation mechanism at the approval boundary
without hard-coding DAP, CR, or blueprint logic.

## Requirements

Addresses: REQ-025

- Hooks are opt-in through flat repo/global config and reuse pre-apply skill
  resolution rather than introducing a second resolution model.
- Hooks run once per accept invocation, only for specs that can transition to
  `accepted`, before placeholder validation and before any status write.
- Accept-specific hook input must unambiguously identify the operation and
  candidate ids without leaking pre-apply target state.
- Hook edits are reloaded before approval; hook failure is fatal to that
  accept invocation, while structurally invalid ids retain per-id behavior.
- The managed `spec-ready` readiness gate must support the accept boundary
  when explicitly configured.

## Design

### Configuration

A new flat list key is supported in repo or global config:

```yaml
pre_accept_skills: [sdd-blueprint-development]
```

The key follows `pre_apply_skills:` parsing and inheritance: a repo value
replaces the global value, including an explicit empty list. With neither
configured there are no hooks. There is no nested hook object or redundant
enable flag.

The managed `spec-ready` and `red-team` hooks are complementary and optional.
`spec-ready` checks readiness; `red-team` reviews feature and ADR designs and
blocks on critical findings or setup errors (FEAT-126). Configure both with
`pre_accept_skills: [spec-ready, red-team]`, or remove either name from the
list to disable that gate.

### Hook contract and execution

Hook skill resolution is shared with pre-apply hooks:

1. `.spec/skills/<name>/`
2. a managed operational library skill or enabled library skill
3. for non-managed skills, an installed `<name>` directory in a known repo
   agent skill dir

The entrypoint is `<skill>/pre-invoke.py`, run with the first available
Python interpreter (`python`, then `python3`) without a shell. The process
working directory is the skill directory. Output streams through accept, and
the configured `agent_timeout` bounds execution.

The environment mirrors pre-apply with an accept-specific target variable:

- `SPEC_REPO_ROOT` — absolute repository path
- `SPEC_ACCEPT_TARGETS` — comma-separated candidate ids for this accept run
- `SPEC_SKILL_DIR` — absolute resolved skill directory

Hook processes are invocation-scoped rather than per-target. Duplicate and
empty names are ignored; invalid names, missing skills, missing hook files,
missing Python, non-zero exits, and timeouts are fatal because the hook was
explicitly configured.

### Accept integration

Acceptance keeps its existing per-id tolerance for structurally invalid
targets: unknown, archived, idea, finished, or status-incompatible specs are
reported and skipped while other candidates can still be accepted. Already
accepted specs remain no-op notes and are not hook targets.

For specs that can transition to `accepted`, spec runs all configured hooks
once before placeholder validation and before writing any status. After the
hooks complete, specs are reloaded so edits made by the hook are what
acceptance validates and approves. A hook that removes a candidate makes the
accept fail. Hook failure stops the invocation before spec writes any status;
spec does not roll back edits the hook itself made, so hooks remain
responsible for idempotence.

Placeholder validation happens after the hook edits. This deliberately lets
a preparer resolve template-like content before approval while preserving
the rule that unresolved placeholders cannot be accepted.

## Acceptance Criteria

- [x] `pre_accept_skills: [name]` is parsed as a flat config list and shown
      in config output/templates.
- [x] A configured repo-owned, enabled-library, managed, or manually
      installed skill hook runs once before acceptance and receives
      `SPEC_REPO_ROOT`, `SPEC_ACCEPT_TARGETS`, and `SPEC_SKILL_DIR`.
- [x] Hook edits are reloaded before placeholder validation and status
      changes; content written by the hook is what gets accepted.
- [x] A failing, missing, invalid, or timed-out hook prevents all status
      writes for that accept invocation.
- [x] Structurally invalid ids keep their existing per-id refusal behavior,
      while valid candidates can still be processed; already accepted specs
      do not invoke hooks.
- [x] Multiple candidates are passed once in `SPEC_ACCEPT_TARGETS`; hooks do
      not run once per target.
- [x] The managed `spec-ready` skill understands `SPEC_ACCEPT_TARGETS` and
      can be enabled with `pre_accept_skills: [spec-ready]`.
- [x] Help, README, config templates, the spec skill, and tests document the
      key, ordering, environment, and failure contract.
