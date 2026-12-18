---
covers: [internal/cmdreport/roadmap.go, internal/cmdcheck/dependency.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, internal/cmdreport/roadmap_test.go, inbox_test.go, internal/cmdspec/inbox_test.go, internal/cmdweb/inbox_test.go, README.md, skills/spec/SKILL.md]
created: 2026-12-03
id: FEAT-063
promoted_from: IDEA-004
status: implemented
title: Make spec roadmap operational by default
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Make spec roadmap operational by default

## Summary

Change `spec roadmap` from a status-grouped inventory into a dependency-aware planning report. The default output separates active work that is ready to advance from work blocked by unsatisfied dependencies, while refined inbox ideas appear separately as work ready to promote. `spec ps` and `spec graph` remain unchanged in this feature.

## Motivation

`spec roadmap` currently mixes planned work with implemented specs and settled ADRs. That makes it a static inventory rather than a forward-looking roadmap. Meanwhile `spec graph` exposes dependency edges without status context. Neither output answers the operational questions users have when choosing work: what can advance next, what is blocked, and what is blocking it.

## Requirements

Addresses: REQ-011

- The default roadmap must show forward-looking work rather than living documentation or settled decisions.
- Dependency information must affect whether work is shown as ready or blocked.
- The output must remain offline, compact enough for terminal use, and suitable for writing to a Markdown file.
- The prior status-inventory behavior must remain available explicitly for compatibility.

## Design

### Active roadmap entries

The default roadmap considers non-archived specs of type `project`, `feature`, `task`, and `adr` whose status is not in `done_statuses`, with type-specific terminal-state exclusions:

- Implemented projects, features, and tasks are complete and excluded.
- Accepted ADRs are settled decisions and excluded.

An ADR with status `implemented` is not treated as settled: ADRs settle by acceptance, so an implemented ADR remains visible as anomalous active work rather than disappearing from every operational view. Accepted projects, features, and tasks remain active until implemented.

Imported documents are not roadmap entries because they are reference material rather than work. They can still appear as dependencies.

Non-deferred refined inbox ideas appear in a separate `Ready to promote`
section and are never treated as typed prerequisites. New and discarded
ideas normally remain inbox-only. All non-archived deferred entries appear
in `Deferred` instead of a readiness section, regardless of type or status
(FEAT-118).

### Dependency satisfaction

`depends_on` means a prerequisite for roadmap purposes, not a loose “related to” reference. Documentation must make that interpretation explicit.

Dependency satisfaction is type-aware:

- A project, feature, or task dependency is satisfied when its status is `implemented`. Completed tasks remain satisfied even if later archived as execution history.
- An ADR dependency is satisfied when its status is `accepted` and it is not archived. An implemented ADR is not satisfied because acceptance is the ADR terminal state.
- An imported dependency is satisfied while it is not archived and not in a done status.
- An idea is never a satisfied dependency because it has not become typed work.
- Archived projects, features, and ADRs, deferred specs, specs in done statuses, ideas, and unknown ids are unsatisfied. Unknown ids already fail validation, but roadmap rendering reports them as missing rather than crashing or silently ignoring them.

These rules use the existing semantic statuses `implemented` and `accepted`; additional custom active statuses are included as active work and do not satisfy dependencies.

### Ready and blocked output

Use direct dependencies only. An active typed spec is blocked when at least one direct dependency is unsatisfied; otherwise it is ready to advance. Do not flatten transitive chains into every descendant — a blocker’s own row explains why it is blocked.

The default Markdown output has these sections, omitting empty sections:

1. `Ready to advance` — active typed specs whose dependencies are all satisfied. Satisfied dependencies are omitted by default to keep the report compact.
2. `Blocked` — active typed specs with unsatisfied dependencies. Each entry includes direct blockers with id, title, type, and status. A missing dependency cannot have a title or type; render it as the id plus `(missing)`.
3. `Ready to promote` — refined ideas awaiting type selection or promotion.

If all sections are empty, output `No active work.` after the roadmap heading.

Sort typed entries nearest-completion-first using the configured lifecycle order in reverse, then id. Unknown statuses sort last. Sort refined ideas newest-first by `created`, then descending id, matching the web board. Do not add a priority field; dependency readiness is the initial ordering signal.

Entries retain links to their spec files and include type and status. Dependency rows link to dependency specs when the file exists.

### Compatibility mode

`spec roadmap --inventory [file.md]` preserves the existing status-grouped inventory behavior for compatibility and export. It does not apply the new ready/blocked grouping. The flag is named `inventory` rather than `all` because the legacy view still intentionally omits archived specs, inbox ideas, and completed tasks. Bare `spec roadmap [file.md]` uses the new operational view. Writing to a file works in both modes.

### Command boundaries

`spec ps` remains compact and unchanged in this feature. The roadmap is intentionally broader than the compact execution queue: in particular, roadmap entries can include active projects even though `spec ps` currently treats accepted non-feature/non-task types as settled. Reconciling that queue semantics question is follow-up work, not part of this feature.

`spec graph` also remains unchanged. A follow-up feature may make graph output consume the same dependency-state semantics, filter the active subgraph, clarify edge direction, and answer reverse-dependency questions such as “what depends on this spec?” Those reverse-dependency views are out of scope here.

## Acceptance Criteria

- [x] The default roadmap excludes archived specs. Implemented projects,
  features, and tasks, done statuses, accepted ADRs, imported documents, and
  new or discarded ideas appear only if grouped under Deferred.
- [x] Draft, proposed, and accepted projects, features, tasks, and unresolved ADRs appear as ready or blocked as appropriate.
- [x] Refined ideas appear only in `Ready to promote`.
- [x] Dependency satisfaction follows the type-aware matrix, including the archived-completed-task case and the implemented-ADR anomaly.
- [x] Documentation states that `depends_on` is a prerequisite, not a loose related-to reference.
- [x] Missing, rejected, deprecated, archived, active, and idea dependencies are unsatisfied and reported distinctly enough for a user to act.
- [x] Blocking uses direct dependencies only, and blocked entries show blocker id, title, type, and status.
- [x] Empty sections are omitted; an empty roadmap prints `No active work.`.
- [x] Typed entries are sorted nearest-completion-first according to configured lifecycle order, then id; refined ideas use the board's newest-first ordering.
- [x] `spec roadmap --inventory` preserves the prior status-grouped inventory output.
- [x] Both default and `--inventory` modes can write to a Markdown file.
- [x] `spec ps` and `spec graph` output are unchanged.
- [x] Help, completion, README, and tests are updated.
