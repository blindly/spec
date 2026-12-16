---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-16T16:08:59Z
commit: 7025a2a97cd68f206b960d21f44153a49c2cc7ec
completed: 2026-12-16
created: 2026-12-16
id: TASK-032
kind: chore
promoted_from: IDEA-029
result: Full CLI help now focuses on spec commands and points to configuration help without naming or describing harnesses. Targeted config and check help retain adapter details, and the README retains Freehand operational guidance. Regression tests cover both help paths; full repository verification passed.
status: implemented
title: When ran without arguments, spec has things about freehand being without sandbox. It should not discuss anything about harness. These can be whatever.
type: task
---

# When ran without arguments, spec has things about freehand being without sandbox. It should not discuss anything about harness. These can be whatever.

## Problem

Running `spec` without arguments prints full help containing Freehand-specific sandbox and trust details, alongside other harness-specific information. This generic introduction should explain spec and its commands, not describe or compare agent harnesses or their security posture.

FEAT-081 is a draft feature that also proposes removing harness-specific material from generic usage, as part of a broader capability-reporting change. This task is limited to cleaning up the no-argument output; it does not implement FEAT-081's registry or reporting design.

## Plan

1. Inspect the no-argument help path and its shared help blocks to identify harness-specific prose, examples, and capability descriptions that appear in the output.
2. Replace or remove that material while preserving a useful introduction, command discovery, and guidance to relevant configuration help. Check the effects on other help entry points that share the same text.
3. Add or update tests for the no-argument output and affected shared help behavior. Run the relevant tests and repository checks.
4. Update the living help specification and reconcile the overlapping usage-output scope in draft FEAT-081. Record the completed work in Outcome.

## Spec Impact

This is behavior-changing, not spec-neutral. Update implemented FEAT-028 to describe the revised full-help behavior, including any effect on shared per-command help. Reconcile FEAT-081's overlapping usage-output requirements so it does not claim this task's work remains undone; leave its broader capability-reporting work in scope.

Deciding whether and where harness-specific safety information should appear outside generic help is not required by this task. Do not remove relevant agent-specific documentation solely to satisfy the no-argument output change.

## Acceptance Criteria

- [x] Running `spec` with no arguments shows a useful introduction and command guidance without discussing specific harnesses, their capabilities, sandboxing, trust behavior, or security posture.
- [x] The no-argument output contains no harness-specific examples or model names; replacement text and examples, if any, are generic.
- [x] Shared help entry points remain usable and accurate after the change; tests cover the no-argument output and any affected shared help behavior.
- [x] FEAT-028 reflects the resulting behavior, and FEAT-081's overlapping scope is reconciled without treating its broader draft feature as implemented.
- [x] Relevant tests and spec validation pass.

## Outcome

Full CLI help now focuses on spec commands and points to configuration help without naming or describing harnesses. Targeted config and check help retain adapter details, and the README retains Freehand operational guidance. Regression tests cover both help paths; full repository verification passed.
