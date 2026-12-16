---
created: 2026-12-16
id: TASK-029
kind: bug
status: implemented
title: advise agent prompt ignores role persona
type: task
---

# advise agent prompt ignores role persona

## Problem

`spec advise` never passes the repo's effective development role
(`.spec/role.md`, or the persona named by `persona:` in `.spec/config.yml`)
to the interpreting agent, unlike apply/refine/draft prompts which inject it
via repo context. Agent advice can therefore ignore the persona the repo
expects agents to adopt.

## Plan

1. Resolve the effective role with `roleFor` when advise runs in agent mode
   and append a "Development role" section to `adviceAgentPrompt`, matching
   the convention used by `RepoContext`.
2. Cover with a test: a repo role file appears in the bounded agent prompt.
3. Update FEAT-066's agent-interpretation section.

## Spec Impact

Not spec-neutral: updates FEAT-066 (spec advise command) — agent mode now
carries the effective development role in the prompt.

## Acceptance Criteria

- [x] When `.spec/role.md` or a configured persona is set, the advise agent
      prompt includes the role text under a "Development role" section.
- [x] With no role set, the prompt is unchanged; deterministic and `--json`
      output are unaffected.
- [x] FEAT-066 documents the role injection.

## Outcome

Done. `cmdAdvise` resolves the effective role via `roleFor` in agent mode and `adviceAgentPrompt` appends it under a "Development role" section, matching the RepoContext convention. Deterministic and --json output unchanged. Covered by TestAdviseAgentPromptCarriesRole and a no-role negative check in TestAdviseAgentModeUsesBoundedSnapshot. FEAT-066 updated.
