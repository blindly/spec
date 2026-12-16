---
created: 2026-12-16
id: TASK-028
kind: bug
status: implemented
title: advise dirty signal counts spec files
type: task
---

# advise dirty signal counts spec files

## Problem

`spec advise` treats every uncommitted path — including files under
`specs/` and `.spec/` — as a dirty worktree, so authoring or staging a spec
makes the baseline recommendation "Finish or review the current change"
instead of suggesting the next spec item. In-progress spec edits are the
material `advise` reads, not unrelated in-flight work; the dirty-worktree
candidate should fire only when files outside the spec surface are
uncommitted.

## Plan

1. Classify `git status --porcelain` paths in `gitAdviceSignal` using the
   same spec-surface convention as the coverage gate (`specs/` and `.spec/`).
   Count spec-surface files separately as informational `spec_files`; only
   non-spec files set `dirty`.
2. Update the dirty candidate reason and the signals summary to reflect the
   new meaning.
3. Update FEAT-066 requirements, precedence note, and acceptance criteria.
4. Extend advise tests: spec-only dirt does not trigger dirty-worktree;
   mixed dirt still does and reports both counts.

## Spec Impact

Not spec-neutral: updates FEAT-066 (spec advise command) — narrows the
documented meaning of the git dirty signal and its precedence entry.

## Acceptance Criteria

- [x] A worktree dirty only under `specs/` or `.spec/` does not produce the
      finish-current-change recommendation; spec edits surface as an
      informational `spec_files` count.
- [x] Uncommitted files outside `specs/` and `.spec/`, including untracked
      files, still produce the dirty-worktree recommendation.
- [x] `--json` reports the split counts; the deterministic precedence is
      unchanged for genuinely dirty worktrees.
- [x] FEAT-066 documents the spec-surface exclusion.

## Outcome

Done. `gitAdviceSignal` classifies each `git status --porcelain` path via `gitpkg.SpecSurfacePath` (specs/ and .spec/, shared with the coverage gate). Spec-surface files increment `spec_files`; only other files set `dirty`/`files`. Dirty-candidate reason and signals summary updated; FEAT-066 documents the exclusion. Covered by TestAdviseSpecOnlyDirtIsNotDirty and TestAdviseMixedDirtCountsSpecFilesSeparately.
