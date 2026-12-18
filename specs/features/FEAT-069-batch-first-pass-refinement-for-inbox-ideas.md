---
covers: [internal/cmdspec/inbox.go, internal/repo/metadata.go, internal/cmdspec/refine_idea_test.go, refine_idea_test.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, skills/spec/SKILL.md]
created: 2026-12-05
id: FEAT-069
promoted_from: IDEA-004
status: implemented
title: Batch first-pass refinement for inbox ideas
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Batch first-pass refinement for inbox ideas

## Summary

`spec inbox refine` runs the standard first-pass refinement on each raw inbox idea. It saves the refined body and suggested spec type on the existing idea so the user can review the result and `spec advise` can consider it. Review, promotion, and acceptance remain explicit human steps.

## Motivation

Raw ideas stay out of `spec advise` until they’ve been refined. When ideas accumulate, invoking `spec refine` for each ID slows down triage. A batch command gives each idea the same first pass: clarify the problem, surface open questions, and suggest a spec type. The user can then review the results together and decide which ideas to pursue.

## Requirements

Addresses REQ-004 (configured agent execution), REQ-006 (safe writes), REQ-013 (untyped idea capture and promotion), and REQ-018 (in-band command help).

- Refine active, unrefined inbox ideas using the same bounded workflow as `spec refine <IDEA-id>` and the design agent class from FEAT-068. Apply the same agent configuration and output validation as single-idea refinement.
- Preserve each idea’s ID and inbox location. Save the refined body, suggested type, and refined status together after successful validation. Leave the original idea intact if refinement or saving fails.
- Skip already-refined ideas on reruns. Exclude discarded, archived, and deferred ideas from the batch.
- Show the current idea ID and report refined, skipped, and failed ideas at the end. Include counts, IDs, and a reason for each failure.

## Design

Select eligible ideas from the inbox at the start of the run and process them serially in ID order. Reuse single-idea refinement for each attempt, including its prompt bounds, output validation, and save path. Keep successful results when an individual idea fails and continue with the remaining ideas. The batch requires a configured design agent; the no-agent single-idea heuristic only suggests a type and is not a first-pass refinement.

Exit with a nonzero status if any attempted refinement fails. A run with no eligible ideas reports that outcome and exits successfully. To retry a failed idea, rerun the batch or invoke `spec refine <IDEA-id>` directly. The first version uses serial execution and has no `--force` option.

`spec inbox` retains its listing behavior. `spec inbox refine --help` documents eligibility, rerun behavior, and exit status.

## Acceptance Criteria

- [x] Given raw, refined, discarded, archived, and deferred ideas, `spec inbox refine` attempts only the raw active ideas, one at a time in ID order. It reports already-refined active ideas as skipped.
- [x] A successful refinement uses the same bounded workflow and FEAT-068 design agent configuration as single-idea refinement. It saves the refined body, suggested type, and refined status on the original inbox idea.
- [x] Successfully refined ideas become eligible for `spec advise`. The batch creates no typed specs and performs no promotion or acceptance.
- [x] If an idea fails because of an agent error, invalid output, or a save error, the original idea remains intact. Earlier successes are retained, later eligible ideas are attempted, and the command exits with a nonzero status.
- [x] The command displays each idea ID before attempting refinement and summarizes counts and IDs for refined, skipped, and failed ideas, with a reason for each failure.
- [x] A rerun skips prior successes and retries still-raw ideas. With no eligible ideas, the command reports that there is no work, makes no agent calls, and exits successfully.
- [x] With no configured design agent, the command reports the missing configuration before attempting ideas and leaves them unchanged.
- [x] `spec inbox` continues to list ideas, and `spec inbox refine --help` describes the batch command’s scope and behavior.
