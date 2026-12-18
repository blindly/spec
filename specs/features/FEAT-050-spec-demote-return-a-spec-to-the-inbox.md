---
covers: [internal/cmdspec/inbox.go, internal/repo/metadata.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, internal/cmdspec/demote_test.go]
created: 2026-12-01
id: FEAT-050
status: implemented
title: spec demote — return a spec to the inbox
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec demote — return a spec to the inbox

## Summary

`spec demote <SPEC-id>` is the inverse of `spec promote`: it turns a
not-yet-real spec back into an inbox idea — deletes the spec file, creates
`IDEA-xxx` carrying the spec's title and body, stamps `demoted_from`, and
rewrites dependents' `depends_on` (spec id → new idea id), exactly as
promote rewrites idea → spec. For specs that were themselves promoted, the
original `IDEA-xxx` id is restored when it's still free.

## Motivation

Promotion is currently one-way, so a spec that was promoted too early sits
on the board as if it were committed work. The manual reversal (re-capture
an idea, reject + archive the spec) is three steps and leaves a dead
spec in history. Demote makes "not yet" a first-class move: the spec goes
back to the inbox where it belongs, and the id history stays honest.

## Requirements

Addresses: REQ-013 (idea capture and typed-spec conversion — this adds the
return direction of the same lifecycle).

## Design

- `demoteSpec(st, id)` in inbox.go beside `promoteIdea`, mirroring
  its structure:
  - Target must be a live spec (type project|feature|task|adr), not an idea,
    not archived (→ "run spec unarchive first").
  - Status gate: `draft`, `proposed`, `accepted` demote freely — they're
    pending work. Implemented tasks record completed work and can be archived.
    For living specs, `implemented` is refused outright: it describes
    code that exists, so demoting it would orphan live behavior from its
    documentation (if it was marked implemented in error, fix the
    status). `deprecated`/`rejected` are refused too; their path is
    `spec archive`.
  - Id: if the spec has `promoted_from: IDEA-xxx` and no current spec
    holds that id, reuse it (true round-trip). Otherwise `nextID("idea")`.
  - New idea frontmatter: `type: idea`, `status: refined` (it was already
    spec-shaped — "ready" on the board), `demoted_from: <spec-id>`,
    `depends_on` carried over if present.
  - Body: the spec's `## Notes`-shaped content carries into the idea
    template's Notes section — the inverse of `ideaNotes`. Sections that
    are spec scaffolding (Summary/Design/Acceptance Criteria headings)
    fold into the notes body rather than being dropped.
  - Dependents: every other spec's `depends_on` entry equal to the
    demoted id is rewritten to the idea id (same loop as promoteIdea).
  - The spec file is deleted last, only after the idea is written and
    dependents updated — partial failure reports what succeeded, like
    promoteIdea.
- `spec demote <id>...` registered in main.go; help line, completion
  entry (`{args: ["spec-id"]}`), README row.
- Out of scope: a web-UI demote button.

## Acceptance Criteria

- [x] proposed/accepted/draft spec demotes → idea created (`status:
      refined`, `demoted_from:` stamped), spec file deleted
- [x] `promoted_from: IDEA-007` + free id → the idea comes back as
      IDEA-007, not a fresh number
- [x] dependents' `depends_on` rewritten spec id → idea id; `spec
      validate` clean afterward
- [x] implemented living spec → hard refusal explaining it's living
      documentation (fix the status if it was marked in error)
- [x] deprecated/rejected/archived spec → refusal naming `spec archive`/
      `spec unarchive`
- [x] demoting an idea → clear error (ideas are already in the inbox)
