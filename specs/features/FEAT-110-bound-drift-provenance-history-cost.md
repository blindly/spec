---
created: 2026-12-13
id: FEAT-110
promoted_from: IDEA-029
status: implemented
title: Bound drift provenance history cost
type: feature
---

# Bound drift provenance history cost

## Summary

FEAT-109 made `spec drift` walk the whole repository's history with full-diff
expansion so it could report strong inferred-but-uncovered changes. On a real
monorepo that is catastrophic: full-diff over every commit expanded ~55k file
lines per run and took **~27s**. This feature keeps the provenance feature but
bounds its cost: inference reads only spec-touching commits (full-diff over
`specs/`, ~1.2s), "changed since checkpoint" is one range diff cached per
checkpoint, and commits that touch neither a spec nor covered code are never
selected. Output is unchanged.

## Motivation

Drift is run interactively and by agents in loops; a 27s command is
unusable. The red-team review flagged the whole-history walk before it shipped
to any large spec-managed repo. The fix must be invisible in behavior: same
`spec drift` output, same staleness rule, same JSON — only cheaper.

## Requirements

Addresses: REQ-038

## Design

History is split by purpose instead of loaded whole:

- **Explicit drift** keeps the existing fast `loadGit` selection (specs/ plus
  covered paths, name-only). Staleness is unchanged.
- **Inference** loads lazily, on first use, a full-diff log over `specs/`
  alone (`loadInference`). A candidate must have landed in a commit that
  touched the spec, so expanding only spec-touching commits is sufficient and
  cheap regardless of repo size. Commits that don't touch a spec never appear.
- **Changed since checkpoint** (`strongInferred`) is a single
  `git diff <checkpoint>..HEAD --name-only` plus the working tree, cached per
  checkpoint because stale specs commonly share one. It no longer walks the
  loaded commit list per spec.

`loadGitDrift` and `loadGitFull` now just set a `full` flag on the fast repo;
all expansion is deferred to `loadInference`.

## Acceptance Criteria

- [x] `spec drift` no longer walks whole-repo history; a scoped regression test
      shows commits touching neither a spec nor covered code are not selected
      while uncovered files co-changed with a spec are still inferred.
- [x] Inference reads only spec-touching commits via a full-diff log over
      `specs/`.
- [x] "Changed since checkpoint" uses one range diff, cached per checkpoint.
- [x] Output, staleness semantics, and JSON (`files`, `explicit_files`,
      `inferred_files`, `coverage_gaps`) are unchanged.
- [x] On a real 1.3k-commit spec-managed monorepo, `spec drift` drops from
      ~27s to ~2.5s with identical output.
