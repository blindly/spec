---
created: 2026-12-12
id: IDEA-029
status: new
title: Bound drift provenance history cost
type: idea
---

# Bound drift provenance history cost

## Notes

`spec drift` now loads the **whole repo's** history with every changed file
(`loadGitHistory` → `git log --name-only --full-diff` over all commits) on
every invocation, so it can report strong inferred-but-uncovered changes as
provenance/`coverage_gap` advice (FEAT-109). This is the fast-path loader the
system view deliberately avoided ("~90% of load time").

Blast radius is narrow: only the explicit `spec drift` command and its
`--json` form use this loader. `spec check`, apply prompts, `spec advise`, and
the web view still use the fast `loadGit` (specs/ + covered paths only).

Measured on this repo: ~0.34s, 410 commits, ~18MB. Fine here; unclear on a
monorepo with 10^5 commits, long paths, and many stale specs — `inferCandidates`
also re-walks all commits per stale spec. Not yet observed as a real problem.

Revisit trigger: `spec drift`/`--json` approaching ~1s on a real monorepo, or
an agent loop calling it repeatedly.

Candidate fixes, cheapest first:

- Cap history to commits newer than the oldest checkpoint that needs
  provenance (keeps the feature, bounds the cost).
- Cache strong-candidate sets keyed like the existing git cache.
- Make provenance opt-in (`--provenance`), keeping default `drift` fast — but
  this changes default output shipped in FEAT-109.
