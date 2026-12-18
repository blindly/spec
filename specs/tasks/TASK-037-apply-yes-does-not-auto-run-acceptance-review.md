---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-18T14:22:08Z
covers: acceptance.go
created: 2026-12-18
id: TASK-037
kind: bug
status: implemented
title: apply --yes does not auto-run acceptance review
type: task
---

# apply --yes does not auto-run acceptance review

## Problem

`spec apply --yes` is intended to proceed unattended without confirmation prompts. It skips implicit-scope confirmation and auto-applies drift-review rewrites, but the post-apply acceptance review does not currently honor `opts.Yes`.

Under the default `acceptance_review: ask` policy, an unattended apply can prompt and receive EOF or skip because stdin is not interactive. In either case, the acceptance review does not run. This was observed with `spec apply FEAT-119 --yes`, which printed the `[y/N]` prompt and finished without a review.

The result is that an unattended run can omit the independent check of whether the implementation meets the spec’s acceptance criteria, despite the user having requested automatic confirmation.

## Plan

1. In `maybeAcceptanceReview` in `acceptance.go`, exclude `opts.Yes` from the `ask`-policy prompt and non-interactive skip gate, as is already done for `opts.flow`. Under `ask`, `--yes` should approve the review without prompting.
2. Preserve the existing eligibility and suppression rules: review only eligible implemented targets, retain the missing-review-agent skip and note, and let `acceptance_review: off` and `--no-review` take precedence over `--yes`. Do not change review verdict handling or apply success semantics.
3. Keep the non-interactive `ask` behavior without `--yes` unchanged, including its note pointing to `acceptance_review: auto`.
4. Add tests using a controlled review agent and input/output to cover `ask` with `--yes`, the non-interactive skip without it, and suppression by `off` and `--no-review` with `--yes`. Retain coverage of existing `ask`, `auto`, and flow behavior.
5. Update FEAT-108 in the same change and run the relevant tests and spec validation.

## Spec Impact

Update FEAT-108, the living specification for independent post-apply acceptance review, to document that `--yes` approves an otherwise eligible review under `acceptance_review: ask`. Document that explicit suppression still takes precedence and that non-interactive applies without `--yes` retain the existing skip behavior. This changes the behavior described by FEAT-108 and REQ-036; it does not introduce a new requirement.

## Acceptance Criteria

- [x] For an eligible implemented target with a configured review agent, `spec apply --yes` under `acceptance_review: ask` runs the acceptance review without a confirmation prompt, including when stdin is non-interactive.
- [x] A non-interactive `spec apply` without `--yes` under `ask` still skips the review and prints the existing note pointing to `acceptance_review: auto`.
- [x] `acceptance_review: off` and `--no-review` each suppress the acceptance review even with `--yes`.
- [x] Existing `auto` and flow behavior, review eligibility, missing-agent handling, and advisory verdict semantics remain unchanged.
- [x] Automated tests cover the changed policy and suppression cases, and FEAT-108 documents the resulting behavior.

## Outcome

Apply now treats `--yes` as approval for an eligible `ask`-policy review,
without changing suppression, agent selection, or verdict handling. Policy
tests cover interactive and non-interactive runs with and without `--yes`,
suppression, and `auto`. FEAT-108 and CLI help describe the behavior.
