---
created: 2026-12-16
id: TASK-035
kind: bug
status: implemented
title: agent prompts diverge from custom spec templates
type: task
---

# agent prompts diverge from custom spec templates

## Problem

With a `.spec/templates/<type>.md` override, agent-written spec bodies
drifted back to the built-in format: `RefinePromptFmt` told the agent to
"keep every existing heading" but also to "clarify the plan, acceptance
criteria, and intended Spec Impact" — built-in names a custom template
may not have. `DraftPromptFmt` embedded the repo template yet its rules
still named `Requirements`/`Acceptance Criteria`; `BootstrapPromptFmt`
named `## Requirements`; the apply prompts named `## Spec Impact` and
`Acceptance Criteria`. Agents that followed those rules added or renamed
sections, then `spec validate` failed the spec on the template's
required headings (TASK-034).

## Plan

1. Pass the effective required-section list (`requiredSectionsFor`) into
   `RefinePromptFmt` and instruct: keep existing headings verbatim, never
   rename to canonical names, add any missing required section.
2. De-hardcode section names across `DraftPromptFmt`,
   `BootstrapPromptFmt`, `RefinePromptFmt`, `TaskApplyPromptFmt`, and
   `ApplyPromptFmt` — refer to template headings and concepts ("the
   task's spec-impact statement") rather than `## ` literals.
3. Update FEAT-060 to cover prompt conformance.

## Spec Impact

Updates FEAT-060 (agent prompts honor the repo template's section names).

## Acceptance Criteria

- [x] `spec refine` prompts list the repo template's required sections
  and forbid renaming headings to canonical names
- [x] No prompt names a built-in `## ` section that a template may not
  define (ADR `## Corrections` convention excepted — additive, not
  template-bound)
- [x] Tests cover the refine prompt's section list

## Outcome

`cmdRefine` injects `requiredSectionsFor` output into `RefinePromptFmt`;
the prompt requires each listed section and forbids renames. Draft,
bootstrap, task-apply, and apply prompts were reworded to reference the
template's headings/concepts instead of hardcoded `## ` names.
`TestRefinePromptListsRepoTemplateSections` covers it end-to-end with a
fake agent.
