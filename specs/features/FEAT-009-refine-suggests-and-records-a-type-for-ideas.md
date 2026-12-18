---
covers: [internal/agent/prompt.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/cmdspec/refine.go, internal/cmddoc/help.go, internal/cmdspec/inbox.go, internal/repo/metadata.go, main.go]
created: 2026-11-01
depends_on: FEAT-008
id: FEAT-009
status: implemented
title: Refine suggests and records a type for ideas
type: feature
verified: cbc841f0916fbfd44c8ca3369c829adb54a64fbb
---

# Refine suggests and records a type for ideas

## Summary

Refining an idea fleshes out its notes and can record a recommended type
with a reason. The inbox shows the recommendation and `spec promote` uses
it as the default when invoked separately.

## Motivation

The inbox (FEAT-008) removes the need to choose a type up front, but you
still have to choose eventually. The refine prompt already asks the agent to
flag type mismatches for typed specs; for ideas, recommending a type is the
point of refining.

## Requirements

Addresses: REQ-013

## Design

- **Prompt for ideas:** refine an idea's notes for clarity and completeness
  without forcing a spec structure, then always end with
  `SPEC-TYPE-SUGGESTION: <project|feature|task|adr>: <reason>`. The prompt
  includes the "choosing a type" guidance from the help page.
- **Recording:** a valid suggestion is saved to the idea's frontmatter as
  `suggested_type` and `suggested_reason`, replacing any earlier one. The
  inbox row shows it as a badge, and the promote form preselects it.
- **Status:** a successful refine (body saved) moves a `new` idea to
  `refined`. A `refined` idea stays `refined`. Refining a `discarded` idea
  errors unless `--force` is given. Archived ideas (FEAT-007) can't be
  refined or promoted at all until they're unarchived.
- **No suggestion:** if the agent omits the line or names an invalid type,
  refine saves the body, prints "no type suggestion from agent", and leaves
  any earlier suggestion in place.
- **Next step:** when refine saves a suggestion, it prints the type and
  the command to promote later (for example, `spec promote IDEA-003 adr`).
  Refinement never prompts or promotes the idea.
- **Without an agent:** refine on an idea doesn't rewrite the body. Instead
  it runs a keyword heuristic and records the result with
  `suggested_reason: "heuristic: …"`:
  - decision words ("instead of", "chose", "alternatives", "vs") lean adr
  - checkbox lists and "should"/"must" lean feature
  - bug fixes, investigations, refactors, migrations, and chores lean task
    unless decision or new-behavior wording takes precedence
  - otherwise, no suggestion
- **Typed specs:** a type suggestion still only warns on a mismatch and
  never changes the type. For an eligible feature, the optional type line
  goes before the final `SPEC-COVERS:` line if both are emitted (FEAT-078).
  Both machine lines are stripped before saving the body.

## Acceptance Criteria

- [x] Refining an idea with an agent that emits a suggestion saves `suggested_type` and `suggested_reason`
- [x] The suggestion line never appears in the saved body
- [x] Refining a `new` idea sets its status to `refined`; refining a `discarded` idea fails without `--force`
- [x] The inbox shows the suggested type as a badge and preselects it in the promote form
- [x] A missing or invalid suggestion prints "no type suggestion from agent" and keeps any previous suggestion
- [x] On a terminal and in non-interactive use, refine prints the separate promote command without prompting or promoting
- [x] With no agent, refine on an idea records a heuristic suggestion and leaves the body unchanged
- [x] Refining a typed spec warns about a suggested type without changing its type
- [x] Tests cover each case with fake agents
