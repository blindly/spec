---
commit: d0571d7bfa14cfbb6c13e61bde5d3f03d80b54c1
completed: 2026-12-07
created: 2026-12-07
id: TASK-015
kind: bug
result: stale skill findings now point to spec skill diff before force, and post-update notes point to those findings
status: implemented
title: stale skill output does not point at diff inspection
type: task
---

# stale skill output does not point at diff inspection

## Problem

A stale skill install is clobber-protected because the installed copy may
contain intentional local edits. The current sync output only says
`sync --force to overwrite`, and `spec update` then summarizes failure as
"run it to resolve" even though plain `spec sync` will refuse the same
stale copy again. The output does not point users at the safe first step:
`spec skill diff <name>`, which shows exactly what `--force` would discard.

This makes routine update output look like a broken update rather than a
protected local divergence, and the remediation note can send users into a
no-op retry loop.

## Plan

1. Extend clobber-protection regression coverage to require diff-first
   guidance in stale sync output.
2. Update stale install messages in `spec sync` and `spec check` to name
   `spec skill diff <name>` before the overwrite remedy.
3. Change the post-update repo-sync note to direct users at the findings
   above rather than telling them to rerun the same plain command.
4. Update FEAT-031's stale copy/audit language, including the obsolete
   copied-install warning wording left behind by TASK-014.

## Spec Impact

User-facing diagnostic correction. Update FEAT-031, which specifies the
post-update resync and audit guidance; FEAT-033 already defines
`spec skill diff` as the way to answer what `--force` would discard.

## Acceptance Criteria

- [x] Stale `spec sync` output tells the user to inspect
      `spec skill diff <name>` before using `spec sync --force`.
- [x] Stale `spec check` output carries the same diff-first guidance.
- [x] The post-update note no longer claims plain `spec sync` resolves a
      clobber-protected stale install.
- [x] FEAT-031 no longer says exact repo copies awaiting link upgrades are
      warnings.
- [x] Regression tests cover the new guidance.

## Outcome

Stale skill findings now point to `spec skill diff` before force, and
post-update notes point to those findings.
