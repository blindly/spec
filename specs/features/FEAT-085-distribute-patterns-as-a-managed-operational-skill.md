---
covers: [internal/repo/templates.go, skills/payload.go, internal/cmdskill/skill.go, internal/cmdskill/skillownership.go, main.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdskill/skillownership_integration_test.go, internal/cmdskill/skillownership_test.go, internal/cmdskill/spec_test.go, internal/cmddoc/help.go, internal/cmddoc/help_topics.go, help_topics_test.go, README.md, skills/spec/SKILL.md, skills/patterns/SKILL.md, specs/features/FEAT-070-distribute-spec-ready-as-a-managed-global-skill.md, specs/features/FEAT-077-managed-skill-version-skew-protection.md, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go]
created: 2026-12-07
id: FEAT-085
status: implemented
title: Distribute patterns as a managed operational skill
type: feature
verified: c00c5bebdac04ce1b60346df9bd286cee3877baf
---

# Distribute patterns as a managed operational skill

## Summary

`patterns` becomes a managed operational skill distributed with the spec
binary in the same way as `spec` and `spec-ready`: embedded as the update
payload, materialized in the global skill library, implicitly enabled at
user level, and installed only into user-level agent skill directories. The
skill is redesigned so its static description selects the general pattern
workflow, while each repository's `.spec/patterns/README.md` supplies the
dynamic topic index. Adding a repo pattern never requires editing the
managed skill payload.

## Motivation

Reusable implementation patterns are project conventions rather than spec
requirements: specs describe what behavior is required, while patterns
describe how a repository repeatedly solves design problems. Keeping that
knowledge in a user-local skill makes it hard to distribute consistently
across machines and harnesses.

The current prototype skill also requires its frontmatter description to be
edited with new trigger keywords whenever a pattern is added. That workflow
conflicts with managed distribution because managed library copies are
owned by the spec binary and direct edits are overwritten. It also puts
repo-specific retrieval data in global tooling rather than in the repository
that owns the pattern.

## Requirements

Addresses: REQ-027

- Distribute `patterns` as a managed operational skill using the same
  embedding, global-library, ownership, update, and install-scope rules as
  the existing managed operational skills.
- Preserve the operational namespace contract: a repo fork at
  `.spec/skills/patterns` remains an explicit override, while the default
  managed copy installs only into user-level agent skill targets.
- The managed skill description must be stable and repo-independent. It must
  not be edited to add keywords for individual patterns.
- Repositories own dynamic retrieval detail in `.spec/patterns/README.md`.
  The skill instructs agents to consult that index when implementation work
  may touch established project conventions or recurring design problems.
- Adding a pattern means adding a markdown pattern file and updating the
  repo-local index; no spec CLI validation or schema is introduced.
- Existing user-created `patterns` library copies or installs are ambiguous
  pre-managed state and must not be overwritten silently.

## Design

### Managed distribution

Add `skills/patterns/` to the embedded managed-skill filesystem and add
`patterns` to the managed operational skill names. No separate hook or spec
subcommand is introduced. Once the payload is embedded, existing managed
skill machinery handles:

- seeding and refreshing the physical library source
- implicit user-level enablement
- installation only into active user-level agent skill targets
- repo forks shadowing the managed source at repo scope
- ownership inventory, version-skew protection, and legacy global `skills:`
  mitigation

`patterns` remains a single-file skill containing only `SKILL.md`.

### Stable retrieval contract

The managed skill description is deliberately broad and stable. It selects
the skill for implementation or review work that may involve reusable
project conventions, for explicit user requests to remember an approach, and
for repeated solutions to the same problem. It does not enumerate topics
such as PWA manifests or platform-specific install behavior; those topics
belong to individual repositories and will drift over time.

The skill body defines two operations:

1. **Consulting patterns.** Before implementing, check for
   `.spec/patterns/README.md`. If it exists, use its index to decide whether
   any pattern is relevant, then read only the relevant pattern files.
   Patterns are conventions rather than requirements and may be departed
   from for a documented reason.
2. **Recording patterns.** When the user asks to remember an approach or the
   same problem is solved repeatedly, add or update a focused markdown file
   under `.spec/patterns/` and index it in `.spec/patterns/README.md` with
   enough topic words for future retrieval. Do not edit the managed skill or
   its frontmatter description.

Pattern files remain plain markdown with recommended sections for problem,
pattern, examples, and caveats. The format is guidance for agents, not a
spec-cli-validated schema.

### Migration and name collision

`patterns` is a more generic name than the existing operational `spec` and
`spec-ready` names, and users may already have created a library or local
skill with that name. First migration therefore follows the existing
ownership rules exactly:

- exact desired legacy links/copies may be adopted when identity proves
  ownership; because `patterns` may be introduced after an inventory exists,
  absence of that name's source proof is treated as its per-skill migration
- divergent pre-existing library sources or installs are preserved and
  reported as ambiguous conflicts
- spec does not silently overwrite, rename, or delete them

A user who wants the managed copy must inspect and reconcile that conflict
once. This conservative migration is preferable to destroying a user skill
that predates the reservation of the `patterns` name.

Update the managed-operational-skill documentation in FEAT-070, the
version-skew documentation in FEAT-077, README/help, and the `spec` skill so
they describe all three operational skills rather than a hard-coded pair.

## Acceptance Criteria

- [x] `skills/patterns/SKILL.md` is embedded and installed as a complete
      managed operational payload.
- [x] The skill description is static and does not instruct users or agents
      to edit it when adding pattern topics.
- [x] The skill body directs agents to use `.spec/patterns/README.md` as the
      repo-local dynamic index and to record new patterns there.
- [x] Global sync seeds and refreshes verified managed `patterns` sources
      and installs them only into user-level targets.
- [x] Repo sync does not install managed `patterns` by default, while
      `.spec/skills/patterns` remains a repo-owned override.
- [x] `patterns` is implicitly enabled at user level; ordinary `use`/`unuse`
      cannot detach the managed operational copy.
- [x] The legacy global `skills:` mitigation protects a `patterns` install
      from older binaries in the same way as `spec-ready`.
- [x] A divergent pre-existing user-owned `patterns` library source or
      install is preserved and reported rather than silently overwritten.
- [x] An exact pre-existing `patterns` link/copy is adopted without changing
      its form even when an ownership inventory already exists.
- [x] Tests cover embedding, global seed/update, repo scoping, overrides,
      legacy mitigation, and ambiguous pre-existing copies.
- [x] Documentation and living specs include `patterns` in the managed
      operational skill set (also `spec`, `spec-ready`, and `red-team`).
