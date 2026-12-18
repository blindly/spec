---
covers: [flow.go, flow_test.go, main.go, commands.go, review.go, help.go, README.md]
created: 2026-12-18
id: FEAT-119
status: draft
title: "spec flow: full lifecycle pipeline for one spec"
type: feature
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
  `spec promote`), done-status specs, and — if FEAT-118 lands — deferred
  specs unless `--force`. It MUST NOT run `spec commit`; finishing prints
  the suggested commit command instead.
- Requirement (h): The review stage MUST be skipped with a note when the
  working tree has no diff to review, and a `findings` verdict MUST fail
  the flow with the report path printed — it is a signal, not a blocker
  the pipeline swallows.

## Design

- New `flow.go` implements `cmdFlow`; `main.go` registers `flow` with
  flag parsing matching `apply`'s manual style (Go's flag package stops
  at the first positional arg).
- Stage plan: a `[]flowStage` computed once from spec status and flag
  bounds; each stage is a function taking `(in, out, errOut)` and
  delegating to the existing implementation (`refine`, `cmdAccept`,
  `cmdApply`, `cmdReview`) rather than duplicating logic. Stages re-read
  spec state at their start, so a pre-apply hook that rewrites the spec
  is honored.
- Refine-as-remediation: before accept, run the cheap deterministic
  checks (`unresolvedPlaceholders`, plus a scoped `spec check` on the
  spec when cheap); if they fail and the design agent is configured, run
  refine then re-check. If no design agent is configured, flow proceeds
  to accept and lets its gates report the failure — refine is best-
  effort, accept is the gate.
- Confirmation: when a TTY is present and `--yes` is absent, print
  "Plan: refine → accept → apply → review (agents: design, —, impl,
  review)" and ask [y/N] once. Non-interactive without `--yes` fails
  with the same convention as `spec apply` with no ids.
- Review scoping: invoke `cmdReview` with the spec id so `selectReviewSpecs`
  scopes the report; empty-diff error maps to "skipped (nothing to
  review)".
- Deferred interplay: if `Spec.IsDeferred` exists (FEAT-118), flow
  refuses without `--force`; otherwise the check compiles to absent.
- Journal: each stage writes through its own command, so apply journal,
  review reports, and drift updates behave exactly as when commands are
  run by hand — no flow-specific bookkeeping is needed for resume.
- Docs: `help.go` workflow section and README gain the command; the spec
  skill's lifecycle description notes flow as the single-command path.

## Acceptance Criteria

- [ ] `spec flow FEAT-x` on a draft spec prints the plan, confirms once,
  then refines (only if needed), accepts, applies, and reviews — ending
  with the spec implemented or a named failed stage.
- [ ] `spec flow FEAT-x --to accept` leaves the spec accepted and runs no
  implementation agent.
- [ ] Killing flow mid-apply and re-running `spec flow FEAT-x` resumes at
  apply rather than re-refining; `--from accept` restarts at accept on a
  draft spec.
- [ ] A spec whose verify fails reports `failed at apply` and exits
  non-zero; nothing after apply runs.
- [ ] `spec flow --print FEAT-x` prints plan + prompts and changes
  nothing on disk.
- [ ] Flow refuses an idea and an archived/done/deferred spec with the
  documented messages; `--force` bypasses only the deferred refusal.
- [ ] A `findings` review verdict exits non-zero and prints the report
  path; a clean tree prints `review: skipped (nothing to review)` and
  succeeds.
