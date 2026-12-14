---
created: 2026-12-14
id: TASK-026
kind: bug
status: implemented
title: Persona applicability is not validated
type: task
---

# Persona applicability is not validated

## Problem

A repo can set `persona:` in `.spec/config.yml`, but nothing validates the
selection:

- If the named persona file is missing, `roleFor` (`persona.go`) returns
  `("", "")` and every agent prompt silently runs with no role block. In a real
  case `persona: dap-developer` pointed at a persona that had been deleted;
  `spec check` passed and all prompts ran role-less.
- `spec check` never inspects the configured persona, so a persona intended for a
  different stack (e.g. a business/consulting persona in a Go CLI repo) is
  accepted without comment.
- `spec config suggest` runs `suggestPrompt` as a bare constant — no
  `repoContext`, no role — so it is persona-blind while every other agent prompt
  carries the role.

The result is a setting the user believes is active that quietly does nothing,
or does the wrong thing.

## Plan

1. Add a persona metadata parser (`applies_to:`/`tags:` in frontmatter or header
   lines), stripped before the body is injected into prompts.
2. Add `repoStackTags(root)` in `describe.go` reusing existing stack detection.
3. Add `checkPersona(cfg, root, out)` called from `cmdCheckScoped` (repo scope):
   missing persona → `FAIL` naming the expected path; `applies_to` disjoint from
   the detected stack → `WARN`.
4. Make `spec status` show a MISSING persona instead of dropping the role line.
5. Append `repoContext` to `suggestPrompt` in `cmdConfigSuggest`.
6. Tests for: missing persona fails check, stack mismatch warns, match/no-tags
   is silent, `.spec/role.md` wins, status shows MISSING, metadata parsing, and
   suggest includes the persona.

## Spec Impact

Behavior change in persona resolution and `spec check`. Add REQ-041 and FEAT-114
(validate configured persona) and update this task's status on completion. The
"does this role fit this task" advisory check is out of scope (a separate idea).

## Acceptance Criteria

- [x] Missing configured persona fails `spec check` with the expected path.
- [x] `applies_to` mismatch yields a warning, not a failure.
- [x] Matching or absent tags, and `.spec/role.md`, stay silent.
- [x] `spec status` reports a MISSING persona.
- [x] `spec config suggest` includes role/repo context in its agent prompt.
- [x] Unit tests cover the above; `spec check`/`go test` pass.

## Outcome

Implemented in FEAT-114. `persona.go` gains metadata parsing and a
`checkPersona` validator called from `spec check`; `describe.go` exposes
`repoStackTags`; `spec status` flags a missing persona; `spec config suggest`
now appends `repoContext` (so the persona reaches the prompt). Tests cover
missing-persona failure, stack mismatch warning, silence on match, role-file
precedence, status output, metadata parsing, and suggest prompt contents.
