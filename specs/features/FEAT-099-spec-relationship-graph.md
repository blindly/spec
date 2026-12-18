---
covers: [internal/repo/repo.go, internal/cmdreport/graph.go, internal/cmdreport/graph_test.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md]
created: 2026-12-11
id: FEAT-099
promoted_from: IDEA-028
status: implemented
title: Spec relationship graph
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Spec relationship graph

## Summary

Draw the relationships that already exist between specs instead of asking
authors to declare a new one. `spec graph` gains derived edges for
`depends_on`, `covers:`, requirement references, and fact-placeholder uses, plus
`--json`, `--dot`, and an `--impact` query that answers "if this file or spec
changes, which specs are downstream?". The graph stays derived from existing
frontmatter and prose, so it cannot drift into a second source of truth.

This extends the existing `spec graph` command and its `findCycle` dependency
check rather than adding a new subsystem.

## Motivation

Most spec relationships are already recorded but never drawn: ordering lives
in `depends_on`, implementation scope in `covers:`, requirement coverage in
REQ references, and definite values in facts. The current `spec graph` shows
only `depends_on`, so the highest-value question — "this file changed; which
specs depend on it?" — needs a manual cross-reference of `covers` and
`depends_on`. A derived graph turns that into one query without introducing
new frontmatter that would rot.

## Requirements

Addresses: REQ-010 (requirement coverage reporting) and REQ-018 (in-band
command help).

## Design

### Edges are derived, not stored

The graph is rebuilt from the loaded store every run. No new frontmatter is
added. Edge kinds:

- **depends_on** — spec → spec, from `depends_on` frontmatter. Direction is
  the declared one (`s --> dep`, i.e. `s` depends on `dep`).
- **covers** — spec → file, from `covers:` frontmatter, matched with the
  existing `coverMatches` rules (directory suffixes and globs). Task and
  archived specs are included only when their `covers`/edges are selected.
- **requirement** — feature → project, when a feature body references a
  `REQ-xxx` defined by a project body. The REQ ids are carried as the edge
  label; duplicate pairs are collapsed.
- **fact** — spec → fact, for each distinct fact-placeholder reference in a spec
  body.

### Output formats

`--format text|mermaid|dot|json` selects the renderer; `--mermaid` remains an
alias for `--format mermaid`. Default `text` is unchanged for the default
edge set: one `A --> B` line per `depends_on` edge, or the existing
"No dependencies declared" message. `mermaid` and `dot` include node labels;
`json` emits a stable, sorted `{nodes, edges}` document with snake_case
fields for agents and tooling.

`--edges deps|covers|reqs|facts|all` filters which edges are emitted. The
default is `deps` to preserve current output; `--all` selects every kind.
Nodes not referenced by a selected edge still appear in diagram formats (as
today), but JSON includes only the nodes reachable from selected edges plus
their spec endpoints.

### Impact query

`--impact <file|id>` prints the upstream impact set: specs that cover the
given file, or the named spec itself, plus every spec that transitively
depends on an impacted spec ("downstream dependents"). The direction follows
`depends_on`: if `A` depends on `B`, changing `B` impacts `A`. With `--json`
the result is `{target, kind, impacted}`. File targets are normalized to
repository-relative slash paths before matching. The query uses all `covers`
matches; it does not apply the drift shared-file threshold.

### Cycles and determinism

The existing cycle warning on stderr and `spec validate` failure are
unchanged. Nodes and edges are sorted by id/kind so output is deterministic.

## Acceptance Criteria

- [x] Default `spec graph` output is unchanged (depends_on text lines or the
      existing empty message), and `--mermaid` still emits a valid diagram.
- [x] `--format json` emits sorted `nodes` and `edges` with stable
      snake_case fields and no new frontmatter keys are required.
- [x] `--edges` selects deps, covers, reqs, and facts independently; `--all`
      includes each, and unknown kinds are rejected with actionable errors.
- [x] Requirement edges connect referencing features to the project defining
      the REQ, and fact edges reflect distinct fact-placeholder references.
- [x] `--impact <file>` returns covering specs plus transitive dependents, and
      `--impact <id>` returns that spec plus transitive dependents; JSON and
      text forms agree.
- [x] Cycle detection, ordering, and validation behavior are unchanged.
- [x] Help, completion, and repository documentation describe the new flags.
