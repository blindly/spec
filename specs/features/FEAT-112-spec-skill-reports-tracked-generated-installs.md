---
covers: [internal/cmdskill/skill.go, internal/cmdskill/skill_tracked_test.go, internal/cmdskill/skill_tracked_integration_test.go, internal/skills/tracked.go]
created: 2026-12-14
id: FEAT-112
status: implemented
title: spec skill reports tracked generated installs
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec skill reports tracked generated installs

## Summary

`spec skill` lists enabled skills and their install state but says nothing
about generated install output that has been committed to git — that advisory
today appears only from `spec sync`, `spec check`, and `spec update`. Because
`spec skill` is where people reason about skill sources and install dirs, it
is the natural place to surface it. This feature runs the existing
tracked-generated audit from the `spec skill` listing.

## Motivation

A repo that commits its generated install dirs (for example `.devin/skills/`)
gets a warning from `spec check`/`spec update`, not from `spec skill`. Users
who inspect skills with `spec skill` see a clean table and never learn that
install output is tracked, even though that command already resolves the
targets and repo root needed to detect it. Surfacing the same advisory there
puts the guidance next to the skill it concerns and removes the surprise of
first learning about it from an unrelated command.

Addresses: REQ-039

## Requirements

- Requirement (a): `spec skill` (the default listing and the `check` subcommand)
  MUST emit the same advisory that `spec check` emits when generated install
  output under a skill target is tracked in git: a warning per affected
  target naming the count, the target dir, and the untrack/inspect guidance.
- Requirement (b): The advisory MUST be reused from the existing audit
  (`reportTrackedGeneratedSkills`) rather than reimplemented, and MUST remain
  advisory (it does not, by itself, fail the command).
- Requirement (c): The advisory MUST appear only in a spec-managed repo (where a
  root target set exists); library-only invocations outside a repo are
  unaffected.
- Requirement (d): `spec skill check`'s existing exit status semantics MUST be
  preserved — the tracked-generated advisory does not change the exit code,
  matching its advisory-only treatment in `spec check`.

## Design

In `cmdSkill`, in the `case "", "check":` branch, after the enabled table and
the existing lint notes, call `reportTrackedGeneratedSkills(st.Root, targets,
out)` (the same function `spec check` uses). It writes to `out` for the
listing and is already silent when there is no git or nothing is tracked, so
no new gating is needed. `targets` is already computed above the switch.

The call is placed so its output follows the skill table; it does not touch
the `bad` counter, so `spec skill check`'s exit status is unchanged.

## Acceptance Criteria

- [x] When generated install files under a skill target are tracked, `spec
      skill` prints the tracked-generated warning naming the target, the
      count, and the untrack/inspect guidance.
- [x] When nothing is tracked (or there is no git repo), `spec skill` prints
      no such warning.
- [x] `spec skill check` shows the same advisory and its exit status is
      unchanged (still nonzero only for skills that are not current).
- [x] A unit test drives `cmdSkill` in a repo that force-tracks a generated
      install and asserts the warning appears; the existing tracked-generated
      tests continue to pass.
