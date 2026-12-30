---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-30T16:41:27Z
covers: [skills/red-team/SKILL.md, skills/red-team/pre-invoke.py, skills/payload.go, internal/agent/run.go, internal/cmdreview/redteam.go, internal/cmdreview/redteam_test.go, internal/cmdskill/skill.go, internal/cmdskill/skill_test.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skillownership_test.go, internal/cmdspec/preapply.go, main.go, redteam_test.go, internal/config/config.go, internal/cmddoc/help.go, internal/cmddoc/help_topics.go, skills/spec/SKILL.md, README.md]
created: 2026-12-23
id: FEAT-126
status: implemented
title: managed red-team skill as a pre-acceptance design review gate
type: feature
---

# managed red-team skill as a pre-acceptance design review gate

## Summary

Distribute `red-team` as a fourth managed operational skill alongside `spec`, `spec-ready`, and `patterns` (FEAT-070), and let repositories opt into it through the existing `pre_accept_skills:` hook mechanism (FEAT-082). When enabled, the skill adversarially reviews the design of specs transitioning to `accepted` — before implementation — so design flaws are caught at the cheapest point in the lifecycle.

The skill reviews design-bearing specs (features and ADRs) and treats tasks as out of scope: task-level review already has acceptance criteria and post-apply review surfaces. Findings are reported back through the hook contract; the skill fails the gate only on critical-severity findings so that false positives or medium/low findings cannot deadlock approval.

## Motivation

Design flaws found after implementation cost an implementation cycle to fix; found at the spec stage they cost an edit. Real example from this repo's own history: an adversarial review of a launcher spec caught that the proposed runner semantics (null stdin, non-foreground process group, SIGKILL on interrupt, mandatory timeout) made the feature impossible to use — a flaw invisible to structural validation and expensive to discover in code.

`spec-ready` already gates *whether a spec is well-formed enough to implement*; nothing gates *whether the design survives hostility*. Post-apply `spec review` and acceptance review examine the implementation, not the plan. A pre-acceptance adversarial pass fills that gap using machinery that already exists.

## Requirements

This feature does not claim an existing project REQ. It distributes a new managed skill and documents opt-in configuration; it must not change the `pre_accept_skills:` hook contract, `spec-ready` behavior, or any lifecycle transition semantics.

## Design

- Add `skills/red-team/SKILL.md` to the embedded payload (`skills/payload.go` picks it up via the existing embed), making `red-team` a managed operational skill distributed and installed exactly like `spec-ready` (FEAT-070): user-level managed source, per-target installs, ownership/skip-stale protection, `spec sync --global` refresh.
- Register `red-team` in the managed-skill inventory wherever `spec`/`spec-ready`/`patterns` are enumerated (managed skill lists, implicit-enable rules if any, docs).
- The skill is opt-in per repo via `pre_accept_skills: [red-team]` (or globally). It receives the same hook input as other pre-accept hooks (operation + candidate ids) and must identify each candidate's type before reviewing.
- Review scope: features and ADRs. Tasks, projects, ideas, and implemented/archived specs are skipped with a brief note, not an error. Projects are living documents whose "design" is the whole repo; ideas are unformed by definition.
- The skill follows the adversarial method already proven in this repo's red-team skill: steelman the spec, enumerate assumptions, attack concrete inputs/paths, rank findings by impact × likelihood, label demonstrated/likely/hypothesis, and produce findings — not fixes.
- Verdict contract: the hook exits nonzero (blocking accept) only when at least one finding is critical severity. High/medium/low findings are printed as warnings and the gate passes; the human approving `accept` sees the findings in hook output. A clean or skipped review exits zero. Malformed hook input or inability to read a spec exits nonzero (fail closed on setup errors, fail open on judgment).
- Findings should name the spec section they challenge so the author can edit the spec in place; the skill does not modify specs itself.
- Document the skill in `skills/spec/SKILL.md` (managed-skill list), README, and `spec help` where `spec-ready` is described, including the type scope, severity-gated blocking, and how to disable (`pre_accept_skills` without `red-team`).

### Review runner

The installed Python entrypoint delegates to the same `spec` binary. The
runner reads the candidate specs and passes only feature and ADR documents
and the review method to the configured review-class agent (with the base
fallback) in one batch. The three public hook environment variables are
unchanged. The bundled launcher uses the running executable and the outer
hook deadline to avoid PATH version skew and give the agent time to shut down.

The agent is instructed to stay read-only and return structured findings
identified by candidate ID, exact spec section, severity, evidence status,
title, and evidence. A valid critical finding blocks even if another entry
is malformed. Missing reviewer configuration or a failed reviewer process
is an operational error and blocks; an invalid reviewer response warns but
cannot establish a critical finding. A reviewer is a configured subprocess,
not a sandbox, and must be trusted to follow the read-only instructions.

Distribution does not activate the gate. An installed but dormant `red-team`
is eligible for the `spec check` and `spec sync` advisory (FEAT-127).

## Acceptance Criteria

- [x] `red-team` is distributed and installed as a managed skill by `spec sync --global`, with the same ownership/stale protections as `spec-ready`.
- [x] With `pre_accept_skills: [red-team]`, `spec accept FEAT-xxx` runs the red-team review before status writes; hook findings appear in output.
- [x] A critical-severity finding blocks acceptance; high/medium/low findings warn and acceptance proceeds.
- [x] Task-type candidates are skipped without failing; feature and ADR candidates are reviewed.
- [x] Setup errors (unreadable spec, malformed input) fail the hook; a spec with no findings passes.
- [x] The skill does not modify spec files; it reports findings against spec sections.
- [x] Docs describe opt-in, scope, severity gating, and interplay with `spec-ready` (complementary: readiness vs hostility).
- [x] Tests cover distribution/install parity with `spec-ready`, hook invocation for each spec type, severity-gated exit codes, and skip behavior. Existing pre-accept execution and skill installation semantics are unchanged.
