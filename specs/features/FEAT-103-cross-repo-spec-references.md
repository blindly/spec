---
covers: [internal/cmdcheck/crossrepo.go, internal/cmdcheck/crossrepo_test.go, internal/cmdreport/crossrepo_test.go, internal/cmdcheck/dependency.go, internal/cmdcheck/validate.go, internal/cmdreport/roadmap.go, internal/cmdreport/graph.go, internal/cmdreport/roadmap_json.go, internal/cmdcheck/check.go, internal/config/config.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-11
id: FEAT-103
promoted_from: IDEA-005
status: implemented
title: Cross-repo spec references
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Cross-repo spec references

## Summary

Coordinated projects span repositories: a Trust consumer feature may depend on
an upstream `ts-engine` API feature. `depends_on` now accepts a
`alias:SPEC-ID` entry (for example `ts-engine:FEAT-020`) that names work in
another **local** spec-managed repo. Aliases resolve offline — an explicit
`repo_aliases:` entry wins, otherwise a bare alias matches a repo in the local
registry by directory basename. `spec roadmap`, `spec graph`, and `spec check`
report these as external dependencies with the upstream status, and
`spec validate` accepts them without requiring the sibling checkout.

## Motivation

A local `depends_on` alone cannot express a cross-repo prerequisite; without
it, a roadmap cannot tell that work is blocked by an upstream repo, and agents
cannot see the upstream status that decides readiness. A networked registry or
service would add fragility and break the offline guarantee (REQ-003). Local
aliases plus the existing repo registry give durable, checkable references that
work on a developer's machine and degrade gracefully when a sibling checkout or
alias is missing.

## Requirements

Addresses: REQ-031

## Design

### Syntax and identity

A cross-repo dependency is a `depends_on` entry of the form `alias:SPEC-ID`.
Local spec ids never contain a colon, so an unqualified id stays local. The id
must match a typed spec id (`PROJ|FEAT|TASK|ADR|DOC|IDEA` plus a number);
malformed entries (`alias:`, `:ID`, `a:b:ID`, `alias:not-an-id`) are treated as
ordinary local ids and fail validation as before, so typos are caught.

### Alias resolution (offline, deterministic)

`resolveRepoAlias` checks `repo_aliases:` config (union of global and repo
lists, each `alias=/abs/or/relative/path`) first; an unqualified alias then
matches a repo whose directory basename equals the alias from the local
registry (`~/.config/spec/repos`). Resolution reads the upstream repo's specs
directly via the existing `Store`; nothing is cached and no network is used.

### Satisfaction

Upstream satisfaction mirrors the local type-aware rules: an `alias:ID` is
satisfied when the upstream spec is an implemented unarchived
project/feature/task, an accepted unarchived ADR, or an active unarchived
imported document; done-status, idea, and deferred objects never satisfy.

### Surfaces

- `spec roadmap` renders external blockers distinctly (`external`, with the
  alias-qualified id and upstream status). Text and `--json` forms both carry
  `external`, `repo`, and `detail` fields. Unresolved refs show `missing`,
  `external`, and the reason.
- `spec graph` draws `alias:ID` as an `external` node with a labeled
  `depends_on` edge. Cycle detection is unaffected: external ids are not
  local nodes.
- `spec check` prints one `WARN` per unresolved alias/path/spec; it never
  fails a check.
- `spec validate` accepts `alias:ID` depends_on entries without resolving
  them, so a missing sibling checkout cannot break validation.

### Non-goals

No bidirectional or mutating links (this repo never writes upstream), no
cross-repo cycle detection (resolution is one-way and lazy), and no cached
upstream snapshots — each command reads live local state so results cannot go
stale. Machine portability of aliases is the user's concern via
`repo_aliases:`.

## Acceptance Criteria

- [x] `alias:SPEC-ID` depends_on entries parse, resolve through
      `repo_aliases:` then the repo registry, and are ignored by local-id
      validation.
- [x] Upstream satisfaction follows the type-aware rules; unresolved
      aliases/paths/specs are reported as missing rather than failing.
- [x] `spec roadmap` (text and `--json`) shows external blockers with the
      upstream status, and `spec graph` draws external nodes/edges.
- [x] `spec check` warns (never fails) on unresolved cross-repo references;
      `spec validate` succeeds without an upstream checkout.
- [x] Help, README, and the `spec` skill document the syntax and alias
      resolution.
