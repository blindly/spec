---
created: 2026-12-05
id: TASK-010
kind: bug
status: draft
title: spec sync creates symlinks spec check rejects for repo-owned skills
type: task
---

# spec sync creates symlinks spec check rejects for repo-owned skills

## Problem

Confirmed bug (reported 2026-12-05): `spec sync` creates exactly the
symlink that `spec check` then rejects — an unsatisfiable loop where
following the check's own remediation advice reproduces the failure.
Affects only repo-owned skills (observed with the `orbit/*` ones);
library and built-in skills are unaffected. Not fixable from user state —
no user action (sync, sync --force, manual relinking) produces a state
both commands accept.

Hypothesis to investigate: the install-time symlink target computation
(`skillLinkTarget` — relative links for repo skills installed inside the
repo, absolute otherwise) and the check-time comparison in
`skillInstallStatus` disagree about either the target path form
(relative vs absolute) or what counts as the correct source for a
repo-owned skill, so the link sync writes never compares as `current`.

Repro shape: repo with a skill in `.spec/skills/<name>` enabled in
`skills:`, run `spec sync` then `spec check` — check rejects the install
sync just created.

## Plan

1. Reproduce with a repo-owned skill; capture the exact link target sync
   writes vs. the target check expects.
2. Trace `skillLinkTarget` vs `skillInstallStatus` for the repo-owned
   case; find where the path forms diverge (relative vs absolute,
   symlink resolution, EvalSymlinks normalization).
3. Fix so one canonical comparison is used both when writing and when
   checking; add regression tests covering repo-owned skills installed
   at repo-internal and user-level targets.

## Spec Impact

Likely spec-neutral bug fix restoring behavior FEAT-026/FEAT-031 already
describe (sync materializes installs that check accepts); update those
specs only if the canonical link form itself changes.

## Acceptance Criteria

- [ ] `spec sync` followed by `spec check` passes for repo-owned skills
      at every install target (repo-internal relative links and
      user-level absolute links).
- [ ] Regression test reproduces the original unsatisfiable loop and
      passes after the fix.

## Outcome

TODO: record what changed when the task is done.
