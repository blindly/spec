---
created: 2026-12-03
id: TASK-001
kind: bug
status: implemented
title: Fix skill status and scoped check filtering
type: task
---

# Fix skill status and scoped check filtering

## Problem

`spec status` reports two stale/missing skill installs even when `spec check`,
`spec check --repo`, `spec check --global`, and `spec skill check` all pass.
The two paths are the repo-targeted `.agents/skills/spec` and
`.devin/skills/spec` installs, which are intentionally absent because the
managed `spec` skill is global.

Scoped checks also resolve and lint every configured skill before deciding
whether that skill belongs to the requested scope. A missing global skill
source can fail `spec check --repo`, and a missing repo skill source can fail
`spec check --global`, contrary to the scoped-audit contract.

## Plan

1. Reproduce both failures with focused tests.
2. Update `spec status` to choose global install targets through
   `skillUsesGlobalTargets`, including the implicit global `spec` skill.
3. Update `checkSkillInstallsScoped` to classify each skill's scope before
   resolving or linting its source, so out-of-scope skills are skipped before
   they can emit warnings or failures.
4. Add tests for the implicit global `spec` skill and missing repo/global
   skill sources under each check scope.
5. Update affected living specs if the intended semantics need clarification.

## Spec Impact

Behavior-correcting fix. Update FEAT-026 if the `spec status` skills summary
needs to state that global-scope skills use user-level targets, and update
FEAT-058 to make explicit that out-of-scope skills are not resolved, linted,
or failed. No new requirement is expected.

## Acceptance Criteria

- [x] `spec status` reports zero stale/missing skills when all repo and
      global installs are current.
- [x] `spec check --repo` ignores missing or stale global-scope skill state.
- [x] `spec check --global` ignores missing or stale repo-scope skill state.
- [x] Bare `spec check` still reports problems from both scopes.
- [x] Focused tests cover implicit global `spec` targeting and wrong-scope
      missing skill sources.

## Outcome

Status now checks user-level targets for global skills, including the
implicit managed `spec` skill. Scoped checks filter skills before resolving
or linting their sources. Bare checks continue to audit both scopes.

Regression tests cover the status summary and missing sources in each
scope. All configured verification commands passed.
