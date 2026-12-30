---
covers: [internal/cmdcheck/lint.go, internal/cmdcheck/lint_test.go, internal/config/config.go, internal/cmdcheck/check.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-11
id: FEAT-102
promoted_from: IDEA-013
status: implemented
title: Semantic spec lint
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Semantic spec lint

## Summary

Structural validation proves the required headings exist and the frontmatter
parses, but a spec can still mislead: a required section can be present and
empty, an implemented spec can carry unchecked acceptance criteria, or an
implemented feature can depend on work that never shipped. `spec check` now
runs a conservative semantic lint over live typed specs and prints one
actionable `WARN` per finding, naming the spec, the problem, and the rule.
Lint complements `spec validate` (structure) and agent refinement (prose); it
does not claim to understand the text and never fails a check by itself.

## Motivation

Structure is a floor, not a ceiling. A spec that passes `spec validate` with
`## Design` followed by nothing teaches an agent nothing; an `implemented`
feature with `- [ ]` criteria signals unfinished work while claiming to
describe shipped behavior; a completed feature named as a blocker for another
implemented feature is a contradiction. These are cheap, deterministic
signals that catch the most common "valid but hollow" specs without asking a
human or agent to read prose. Flagging them where users already look —
`spec check` — keeps the feedback loop tight and non-blocking.

## Requirements

Addresses: REQ-030

## Design

### Scope

Lint runs inside `spec check` (repo and default scopes, not `--global`), over
specs that are live, typed, and past `draft`. Drafts are exempt unfinished
workspace; archived and idea objects are not living specs. Findings are
advisory `WARN` lines and never contribute to the check failure count.

### Rules

- `empty-section` — a required level-two section (per `requiredSectionsFor`,
  which honors `.spec/templates/` overrides) is
  present but contains nothing an author wrote. Blank lines, HTML comments,
  bare list markers, and untouched template placeholders (TODO markers or the
  unexpanded title token) do not count as content.
- `unchecked-criteria` — an `implemented` spec's `Acceptance Criteria`
  contains one or more unchecked `- [ ]` items alongside (or instead of)
  checked ones. Implemented specs describe shipped behavior; unchecked
  criteria are a signal the status or the list is stale.
- `unsatisfied-dependency` — an `implemented` feature or project declares a
  `depends_on` on a live spec that is not yet satisfied by the type-aware
  rules used by `spec roadmap` (e.g. an unimplemented project/feature).

Section detection respects fenced code blocks so quoted examples are ignored,
reusing the same fence-aware scan used elsewhere.

### Suppression

Rules can be suppressed with `lint_ignore:` — a config key (union of global
and repo lists) and a per-spec frontmatter list. Each accepts individual rule
names or `all`. This lets a repo silence noise from a rule without disabling
the others, and lets a single spec opt out where its shape is intentional.
The separate dormant-skill-gate advisory in `spec check` and `spec sync`
(FEAT-127) uses config-level `lint_ignore: [dormant-skill-gate]` (or `all`)
only, since the finding is not about a particular spec.

### Non-goals

Version/metadata contradiction checks and autofixes are out of scope: this
repository has no `version:` frontmatter field, so there is no reliable
contradiction to test, and silent autofixes across prose are unsafe. `spec
validate` remains the failing structural gate; lint stays advisory.
`spec-ready` keeps its narrower pre-approval role (placeholders + validation)
rather than duplicating lint.

## Acceptance Criteria

- [x] `spec check` warns (never fails) on empty required sections, unchecked
      criteria on implemented specs, and unsatisfied dependencies on
      implemented features/projects.
- [x] Drafts, archived specs, and ideas are skipped.
- [x] Findings name the spec and rule and are emitted in spec-id order.
- [x] `lint_ignore:` suppresses rules per config (union) and per spec, with
      `all` disabling every rule.
- [x] Section scanning ignores fenced code blocks; placeholder-only sections
      do not count as content.
- [x] Help and README document the lint behavior and the `lint_ignore` key.
