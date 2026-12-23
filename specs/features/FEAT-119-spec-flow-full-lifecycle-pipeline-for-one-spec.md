---
covers: [internal/cmdspec/flow.go, internal/cmdspec/flow_test.go, flow_test.go, main.go, internal/cmdspec/apply.go, internal/cmdspec/accept.go, internal/cmdspec/refine.go, internal/cmdspec/args.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/agent/prompt.go, internal/cmdreview/acceptance.go, internal/cli/exitcode.go, internal/cmdreview/review.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md]
created: 2026-12-18
id: FEAT-119
status: implemented
title: "spec flow: full lifecycle pipeline for one spec"
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# spec flow: full lifecycle pipeline for one spec

## Summary

Taking a spec from draft to reviewed implementation means running four
commands in order — `spec refine`, `spec accept`, `spec apply`, `spec
review` — each with its own agent role, gates, and flags. The only
guidance is `spec advise`, which names the next step but never runs it.
This feature adds `spec flow <id>`, a pipeline command that plans the
remaining lifecycle stages from the spec's current state and executes
them in order, stopping at the first failed gate. Because every stage is
already gated by the spec's on-disk state, a failed or interrupted flow
resumes correctly on re-run with no bookkeeping.

## Motivation

The status lifecycle (draft → proposed → accepted → implemented) exists to
force checkpoints, and today the checkpoints are also separate commands a
user has to know and sequence. That is fine interactively but poor for two
real use cases: batch-driving several well-understood specs, and handing
an agent ("implement FEAT-074 end to end") a single entry point instead of
teaching it the command sequence.

The naive objection — that chaining collapses the human accept checkpoint
— is handled by confirmation, not by removing stages: `spec flow` prints
the stage plan and asks for one up-front consent (mirroring `spec apply`'s
implicit-scope prompt), and `--to accept` gives a "prepare but don't
implement" bound for users who want the checkpoint back.

Refine is treated as remediation, not a mandatory stage: flow runs it only
when the spec is in a pre-acceptance status and fails readiness
(placeholders, spec-ready gate), so a well-written spec does not pay an
extra design-agent run on every flow.

## Requirements

Addresses: REQ-045

- Requirement (a): `spec flow <id>` MUST compute a stage plan from the
  spec's current state — draft/proposed specs plan [refine-if-needed,
  accept, apply, review]; accepted specs plan [apply, review];
  implemented specs plan [review] only — print the plan, and obtain one
  interactive confirmation before the first agent run unless `--yes` or
  non-interactive invocation rules already cover it.
- Requirement (b): Each stage MUST reuse the existing command's gates and
  agent role: refine → design agent; accept → `pre_accept_skills` +
  placeholder check; apply → `pre_apply_skills`, implementation agent,
  `verify:`, acceptance review, drift review; review → review agent over
  the working-tree diff scoped to the spec.
- Requirement (c): The refine stage MUST run only when the spec needs it
  (unresolved placeholders or readiness-gate failure); `--no-refine` MUST
  skip it unconditionally and `--force-refine` MAY force it.
- Requirement (d): On any stage failure flow MUST stop, name the failed
  stage and its error, and exit non-zero. Re-running `spec flow <id>`
  MUST resume from the stage that failed because stages are gated by
  current spec state; `--from <stage>` MUST allow explicit restart
  points.
- Requirement (e): `--to <stage>` MUST bound the pipeline (`--to accept`
  prepares without implementing; `--to apply` skips review); `--from` and
  `--to` MUST accept the stage names refine, accept, apply, review.
- Requirement (f): `--print` MUST emit the stage plan and the agent
  prompt(s) that would run without executing anything, mirroring `spec
  apply --print`.
- Requirement (g): Flow MUST refuse archived specs, ideas (direct to
  `spec promote`), done-status specs, and deferred
  specs unless `--force`. It MUST NOT run `spec commit`; finishing prints
  the suggested commit command instead.
- Requirement (h): The review stage MUST be skipped with a note when the
  working tree has no diff to review. A `findings` verdict MUST fail the
  flow by default and print the report path. With `--review-findings=severity`
  (FEAT-122), only unambiguously low-only findings may pass, with a warning,
  the findings verdict, and the retained report path. Unclassifiable reports
  and review execution failures MUST still stop the flow.

## Design

- `internal/cmdspec/flow.go` implements `CmdFlow` and parses flags using
  the same manual style as `apply` (Go's flag package stops at the
  first positional arg). `main.go` registers the command.
- Stage plan: a slice of stages computed once from spec status and flag
  bounds; each stage is a function taking `(in, out, errOut)` and
  delegating to the existing implementation (`Refine`, `CmdAccept`,
  `CmdApply`, `ReviewChanges`) rather than duplicating logic. Stages re-read
  spec state at their start, so a pre-apply hook that rewrites the spec
  is honored.
- Refine-as-remediation: preview unresolved placeholders and, when
  `spec-ready` is configured, target-local readiness checks such as required
  sections and feature coverage. If an issue is found and a design agent is
  configured, refine and recheck. Never probe arbitrary hooks: the accept
  and apply stages still run their configured hooks, which can also report
  repo-wide problems. With no design agent, both execution and `--print`
  omit refine from the plan (unless `--force-refine` was requested) and
  proceed to the downstream gate.
- Confirmation: print the stage plan with agent roles and ask [y/N] once.
  Non-interactive runs require `--yes`. Approval covers optional post-apply
  acceptance review and drift rewrites when those reviews are enabled.
- Apply owns persistence through its existing journal. In flow, the agent
  leaves the status alone and reports `SPEC-IMPLEMENTATION: complete`; apply
  marks the spec `implemented` only after verify passes. A custom wrapper
  that marks it `implemented` as its completion signal is also supported:
  put it back at its pre-verify status while checking. This preserves edits
  for a retry without needing a flow journal or changing standalone apply.
- Review reuses the review command's implementation with an explicit spec
  ID and the working-tree diff. An empty diff is a successful skip;
  `findings` leave a report to consult whether they block or are low-only
  under the opt-in severity policy.
- Preview renders the top-level stage prompts from the current spec and
  diff, without running hooks or agents. Later prompts may differ once
  earlier stages change the working tree.
- Deferral is enforced via `Spec.IsDeferred`; `--force` only overrides that
  refusal. It does not bypass placeholders or a configured hook.
- Docs: the workflow section in `internal/cmddoc/help.go` and the README
  describe the command; the spec skill notes flow as the single-command
  lifecycle path.

## Acceptance Criteria

- [x] `spec flow FEAT-x` on a draft spec prints the plan, confirms once,
  then refines (only if needed), accepts, applies, and reviews — ending
  with the spec implemented or a named failed stage.
- [x] `spec flow FEAT-x --to accept` leaves the spec accepted and runs no
  implementation agent.
- [x] Killing flow mid-apply and re-running `spec flow FEAT-x` resumes at
  apply rather than re-refining; `--from accept` restarts at accept on a
  draft spec.
- [x] A spec whose verify fails reports `failed at apply` and exits
  non-zero; nothing after apply runs.
- [x] `spec flow --print FEAT-x` prints plan + prompts and changes
  nothing on disk.
- [x] Flow refuses an idea and an archived/done/deferred spec with the
  documented messages; `--force` bypasses only the deferred refusal.
- [x] A `findings` verdict exits non-zero by default and prints the report
  path. With the severity policy, a low-only review succeeds but still prints
  a warning, the findings verdict, and the report path. A clean tree prints
  `review: skipped (nothing to review)` and succeeds.
