---
created: 2026-12-16
id: TASK-036
kind: chore
status: draft
title: migrate SDD artifacts to spec-native format
type: task
---

# migrate SDD artifacts to spec-native format

## Problem

Blueprint repos using the SDD workflow (target: `dap-test-6`) write
`design.md` and `plan-001.md` as freeform documents inside
`specs/features/`. They are not valid specs — `id: design`/`plan-001`
fail the `FEAT-` prefix check and `status: Complete` isn't a configured
status — and the content duplicates the feature spec: the design doc's
Purpose/FRs/NFRs/ACs/constraints/dependencies are the *answered* form of
the feature template's questionnaire sections. Result: mass
`spec validate` failures and two parallel documentation systems.

Fix direction: make the SDD workflow spec-native — the feature spec
carries the design content, plan items become TASK specs, and the
authoring skill emits spec files instead of loose documents.

## Plan

1. **Skill first.** Update the `sdd-blueprint-development` skill to emit
   spec files: feature spec via `spec new feature` + filled questionnaire
   body; one TASK spec per plan item with `depends_on:` chains and
   `kind:` set. The skill must read `.spec/templates/` at runtime rather
   than hardcoding section names (repo overrides differ). Keep the skill
   repo-local if SDD is blueprint-repo-specific; a global skill must not
   assume one repo's section names.
2. **Commit `.spec/templates/task.md`** matching the repo's task shape.
   Keep the `## ` heading count minimal — every level-two heading is
   required on every task spec.
3. **Rewrite feature template section 10** ("SDD Artifacts") to direct
   authors to `spec new task` per implementation step instead of
   design.md/plan-001.md.
4. **Migrate existing artifacts:**
   - Merge `design.md` content into the owning FEAT spec's questionnaire
     sections, preserving `FR-n`/`NFR-n`/`AC-n` identifiers verbatim
     (plan tasks may reference them).
   - Split `plan-001.md` into TASK specs (one spec per work item, real
     acceptance criteria, `depends_on` for phase order). Alternative for
     coarse granularity: the whole plan as one TASK spec with the
     checklist inside.
   - Fix existing `TASK-00x` files to the committed task template.
   - `spec refine FEAT-xxx` or hand-fill feature specs missing template
     sections.
   - Verify `spec validate` is green, **then** `git rm` the loose
     artifacts in the same commit (merge → verify → delete → one revert
     rolls it back).
5. **Gate:** prefer existing mechanics — `accepted` status requirement
   on `spec apply` plus the spec-ready `covers:` gate. Use
   `pre_apply_skills:` in `.spec/config.yml` only if a blocking hook is
   still needed; verify the hook actually aborts apply before relying on
   it.
6. **Statuses:** map SDD vocabulary in the skill — `Planned`→`draft`,
   `In Progress`→`accepted`, `Complete`→`implemented`. Do not retune
   `statuses:` config unless required; spec lifecycle semantics key off
   the built-in names.
7. **Document the convention** in the repo's AGENTS.md outside the
   managed `spec:creation-guide` markers, so non-skill readers see the
   artifact→spec mapping.

## Spec Impact

Repo-external: executes in the target blueprint repo. No PROJ/FEAT
updates here; the spec tool's behavior is unchanged (TASK-034/035
already fixed validation/prompt template conformance).

## Acceptance Criteria

- [ ] `spec validate` passes clean in the target repo
- [ ] No `design.md`/`plan-001.md` files under `specs/features/`; their
  content lives in the owning FEAT spec / TASK specs with FR/NFR/AC ids
  preserved
- [ ] TASK specs have valid frontmatter, `kind:`, and `depends_on`
  chains reflecting plan order
- [ ] `sdd-blueprint-development` emits spec files (feature + tasks)
  instead of loose docs; template sections read at runtime
- [ ] The pre-apply gate (accepted status / spec-ready / pre_apply_skills)
  blocks implementation before task specs exist
- [ ] AGENTS.md documents the artifact→spec convention

## Outcome

TODO: record what changed when the task is done.
