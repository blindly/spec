---
commit: db2d29a97354d8a9cf71575e33a6778a4cfe41f6
completed: 2026-12-10
created: 2026-12-10
id: TASK-021
kind: chore
result: Expanded embedded spec-skill reminder guidance end to end; documented guidance ownership in FEAT-023; added regression assertions; refreshed VERSION, rebuilt, and synced managed skills; verification passed.
status: implemented
title: complete reminder usage guidance in spec skill
type: task
---

# complete reminder usage guidance in spec skill

## Problem

The managed `spec` skill mentions reminders, but the guidance is incomplete
as operational usage documentation: it does not clearly teach agents how to
inspect reminders, remove obsolete entries, or interpret elapsed-day versus
calendar-period cadences. Agents should not need to infer the command
surface from README/help when the skill is supposed to be the usage guide.

## Plan

1. Add regression coverage that the embedded spec skill teaches reminder
   inspection, add/done/remove operations, cadence meaning, and how to
   handle due obligations.
2. Expand the skill's reminder rule into a compact but complete usage
   summary: `.spec/reminders.yml` is committed shared state; inspect with
   `spec remind`/`spec remind list`; add with cadence and optional spec
   link; mark done after performing the work; remove obsolete entries;
   understand elapsed-day versus calendar-period cadences; never ignore due
   reminders surfaced in status/check/advise/agent context.
3. Update FEAT-023's acceptance criteria to cover the skill guidance.
4. Refresh VERSION because the embedded skill payload changes, rebuild and
   sync the managed skill, then run verification.

## Spec Impact

Agent-operational guidance change. Update FEAT-023, which owns recurring
reminders and already covers `skills/spec/SKILL.md`. No CLI behavior
changes.

## Acceptance Criteria

- [x] The embedded spec skill teaches reminder inspection, adding,
      completion, removal, optional spec linkage, cadence semantics, and due
      obligation handling.
- [x] FEAT-023 documents that the bundled skill carries complete reminder
      usage guidance.
- [x] Regression tests assert the skill contains the reminder guidance.
- [x] VERSION is refreshed before rebuilding, managed skill installs are
      synced, and repository verification passes.

## Outcome

Expanded embedded spec-skill reminder guidance end to end; documented guidance ownership in FEAT-023; added regression assertions; refreshed VERSION, rebuilt, and synced managed skills; verification passed.
