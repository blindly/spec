---
covers: [internal/cmdcheck/check.go, internal/cmdcheck/lint_test.go, internal/cmdcheck/lint.go, internal/cmdskill/skill.go, internal/cmdskill/skillownership.go, internal/cmdskill/gates.go, internal/cmdskill/gates_integration_test.go, internal/cmdskill/skillownership_test.go, internal/cmdskill/skillownership_integration_test.go, internal/config/config.go, internal/cmddoc/help.go, skills/spec/SKILL.md, README.md]
created: 2026-12-23
id: FEAT-127
status: implemented
title: spec check and spec sync warn when an installed skill gate is not enabled
type: feature
---

# spec check and spec sync warn when an installed skill gate is not enabled

## Summary

`spec check` and `spec sync` gain an advisory warning when a skill that ships a `pre-invoke.py` hook (the gate contract used by `spec-ready` and `red-team`) is installed and resolvable but is not referenced by either `pre_apply_skills:` or `pre_accept_skills:` in the effective config. The warning names the skill and the config keys that would activate it, closing the discoverability gap where a distributed gate exists but silently never runs. `spec sync` reports it because sync is when installs change and is the natural moment to notice a newly installed gate sitting dormant.

## Motivation

Managed gate skills are opt-in via `pre_apply_skills:`/`pre_accept_skills:`, but nothing surfaces the gap between "installed" and "enabled." A user who installs `red-team` globally reasonably expects it to run; today the only way to learn it doesn't is to read docs or wonder why `spec accept` shows no review. A `spec check` warning makes the dormant state visible without changing any behavior — warnings never fail the check, matching the existing lint model.

## Requirements

This feature does not claim an existing project REQ. It adds warnings only; it must not change hook execution, config semantics, or any pass/fail outcome of `spec check`.

## Design

- Enumerate spec-managed skills installed from their resolved source (links or matching copies). Warn when the source contains a regular `pre-invoke.py` file and the skill is not named in either effective hook list.
- For each such skill, emit `WARN  skill gate "<name>" is installed but not enabled — add it to pre_apply_skills: or pre_accept_skills: to activate` (wording may vary; it must name the skill and both keys).
- Detection is by the presence of `pre-invoke.py` in the resolved skill source, not a hardcoded skill list — any present or future gate skill is covered, and ordinary skills without hooks never warn.
- A skill referenced by *either* hook list counts as enabled; the warning does not distinguish which boundary it guards (that choice belongs to the repo).
- Warnings are advisory: they contribute to output but never to the problem count or sync's non-current count, consistent with semantic lint and other WARN paths.
- `spec sync` emits the same warning after installing skills (repo sync and `--global` sync alike, evaluated against the effective config visible at that scope). It remains purely informational: the advisory neither changes the exit status nor writes config. Existing sync bookkeeping is unchanged.
- Default and `--repo` checks, and repo sync, evaluate available repo and inherited global skills using effective repo config and repo shadowing. `--global` check and sync use only global skills and config.
- Suppress via `lint_ignore: [dormant-skill-gate]` or `lint_ignore: [all]` in the applicable config; per-spec suppression is not applicable.
- Document the warning in `skills/spec/SKILL.md` and README where `pre_accept_skills:`/`spec-ready` are described.

## Acceptance Criteria

- [x] With `red-team` (or `spec-ready`) installed and resolvable but absent from both hook lists, `spec check` prints a WARN naming the skill and both config keys; the check still passes.
- [x] `spec sync` (repo and `--global`) prints the same warning for dormant gate skills without failing or writing config.
- [x] Adding the skill to either `pre_apply_skills:` or `pre_accept_skills:` silences the warning in both commands.
- [x] Skills without `pre-invoke.py` never produce the warning; unresolvable or disabled skills do not warn.
- [x] The warning does not affect `spec check`'s exit status or problem count, nor `spec sync`'s exit status.
- [x] Help/docs mention the warning alongside the hook configuration keys.
- [x] Tests cover enabled/disabled states, both hook lists, non-hook skills, sync output, and exit-status neutrality. Existing check and sync behavior is unchanged.
