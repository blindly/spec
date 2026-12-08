---
commit: 8af39207dc34565ef8eb1f53cf5fbf3d499bb6e6
completed: 2026-12-07
created: 2026-12-07
id: TASK-016
kind: bug
result: summary skill listings render exact copy fallbacks as current and show the target-state legend only for actionable install states
status: implemented
title: skill list treats valid copied installs as noise
type: task
---

# skill list treats valid copied installs as noise

## Problem

A matching copied skill install is a supported fallback, but the normal
`spec skill` listing still decorates every affected row with
`target:copied` and always prints the install-state legend. On platforms
where symlink creation is unavailable (notably Windows without symlink
privileges), every row can carry the same non-actionable annotation. That
makes healthy output look dirty and trains users to ignore the status
column.

## Plan

1. Add regression coverage for a copied-but-current install in the normal
   skill listing.
2. Render copied-but-current installs as `current` in the summary listing,
   while keeping `copied` as the internal/detail status used by sync and
   diff inspection.
3. Print the install-state legend only when an actionable target state
   (`relink`, `stale`, or `missing`) is present; omit it from healthy
   listings.
4. Update FEAT-030 and FEAT-033 so the living specs describe the quieter
   summary behavior.

## Spec Impact

Behavior-correcting fix. Update FEAT-030 and FEAT-033: exact copies remain
valid fallback installs and keep their detailed inspection status, but the
summary skill listing treats them as current and reserves status/legend
noise for actionable states.

## Acceptance Criteria

- [x] An exact copied install does not produce `target:copied` noise in
      `spec skill` or `spec skill check` summary output.
- [x] A healthy listing omits the install-state legend.
- [x] `relink`, `stale`, and `missing` target states are still shown, with
      the legend available when they appear.
- [x] `copied` remains distinct internally so `spec sync` can upgrade a
      copy to a link and `spec skill diff` can inspect the install form.
- [x] FEAT-030 and FEAT-033 accurately describe the behavior.

## Outcome

summary skill listings render exact copy fallbacks as current and show the target-state legend only for actionable install states
