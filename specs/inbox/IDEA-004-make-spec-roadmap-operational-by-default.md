---
created: 2026-12-03
id: IDEA-004
status: refined
suggested_reason: This changes `spec roadmap` from a status inventory into a dependency-aware planning view and clarifies the role of `spec graph`.
suggested_type: feature
title: Make spec roadmap operational by default
type: idea
---

# Make spec roadmap operational by default

## Notes

`spec roadmap` currently mixes planned work with implemented specs and settled ADRs. That makes it a status inventory, not a roadmap. Meanwhile `spec graph` exposes dependency edges without status context. Neither answers the operational questions: what can advance next, what is blocked, what is blocking it, and what depends on a given spec.

Proposed direction: make `spec roadmap` the dependency-aware planning report. Keep `spec ps` compact and single-purpose. Treat `spec graph` as visualization/export of the same dependency data rather than the primary operational interface.

Default roadmap entries should be forward-looking:

- Include non-archived projects, features, tasks, and ADRs whose status is neither `implemented` nor in `done_statuses`. Accepted ADRs are settled and excluded; accepted projects, features, and tasks remain active until implemented.
- Exclude imported documents as roadmap entries because they are reference material, not work. They can still appear as dependencies.
- Show refined inbox ideas in a separate “ready to promote” section. New and discarded ideas stay in the inbox.

Dependency satisfaction should be type-aware:

- A project, feature, or task dependency is satisfied when it is `implemented`. Completed tasks remain satisfied even if later archived as execution history.
- An ADR dependency is satisfied when it is `accepted` and not archived.
- An imported dependency is satisfied while the imported document is valid: not archived and not in a done status.
- An idea is never a satisfied dependency because it has not become typed work.
- Archived projects/features/ADRs, rejected or deprecated specs, and unknown ids are unsatisfied. Unknown ids should already fail validation, but the roadmap should still report them distinctly rather than crash or silently ignore them.

Use direct dependencies for blocking. An item is blocked when at least one direct dependency is unsatisfied; display those direct blockers with id, title, type, and status. Do not flatten transitive chains into every descendant — the blocker’s own row can explain why it is blocked.

Suggested default sections:

1. `Ready to advance` — active typed specs with all dependencies satisfied.
2. `Blocked` — active typed specs with unsatisfied dependencies, annotated with their blockers.
3. `Ready to promote` — refined ideas awaiting type selection/promotion.

Sort active items nearest-completion-first using the configured lifecycle order, then id. Do not add a priority field in this feature; dependency readiness is the initial ordering signal.

`--all` should preserve the existing status-grouped inventory behavior as a compatibility/export mode. Archived specs remain outside the roadmap because they have their own archive view.

Keep graph filtering and Mermaid presentation changes out of this feature. A follow-up FEAT should make `spec graph` consume the roadmap's dependency-state semantics, default to the active subgraph plus the dependency nodes needed to explain edges, omit isolated completed nodes unless `--all` is used, and make edge direction explicit — preferably prerequisite → dependent with a `blocks` label, or the current direction with a `depends on` label.

Recommendation: keep `spec ps` strictly compact in this feature. `ps` is the queue equivalent of a process listing; `roadmap` is the planning report that explains readiness and blockers. Revisit a compact blocked indicator in `ps` only after the roadmap semantics have been used in practice.

Open question: Should a later `spec ps` enhancement show only a compact blocked/ready marker, or should detailed dependency explanations remain exclusive to `spec roadmap`?
