---
covers: [internal/cmdcheck/check.go, internal/repo/checkscope.go, internal/cmdskill/skill.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/repo/facts_test.go, README.md]
created: 2026-12-03
id: FEAT-058
status: implemented
title: Scoped spec check
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Scoped spec check

## Summary

`spec check` can limit its audit to repository state or user-level managed
skill state, making failures easier to isolate without weakening the default
strict check.

## Motivation

A stale global skill currently makes the whole repository check fail even
when facts, hooks, specs, and drift are clean. Operators need a way to
distinguish local repository problems from user-level integration drift.

## Requirements

Addresses: REQ-014, REQ-016, REQ-017

## Design

- `spec check` with no flags audits both scopes.
- `spec check --repo` checks repository-owned state only: fact references,
  secret leaks, reminders, repository-targeted skill installs, resolved git
  hooks, and spec drift.
- `spec check --global` checks only user-level managed skill installs,
  including the managed `spec` skill and skills enabled from the global
  config, plus their compatibility inventory (FEAT-077). It does not
  require a spec-managed repository and never writes files.
- Scoped install audits skip out-of-scope skills before source resolution,
  linting, and install validation. A missing source fails only checks that
  include the skill’s scope.
- The dormant-gate advisory (FEAT-127) evaluates installed gates available
  to the repo under its effective config (including global skills). This
  does not extend the `--repo` install audit. `--global` advises using only
  the global installs and config.
- `--repo` and `--global` are mutually exclusive.
- Missing or stale user-level installs fail with repair guidance. If an
  unsupported format or ambiguous ownership blocks repair, findings name
  the path and tell the user to upgrade or inspect instead (FEAT-077).
- Completion and help document both flags.

## Acceptance Criteria

- [x] `spec check --repo` passes when only a global skill install is stale.
- [x] `spec check --global` reports a stale global skill install without
      running repository drift or hook checks.
- [x] Bare `spec check` reports both repo and global problems.
- [x] Passing both scopes is a usage error.
