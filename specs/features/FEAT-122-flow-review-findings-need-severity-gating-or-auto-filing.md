---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-23T19:38:04Z
covers: [internal/cmdspec/flow.go, internal/cmdspec/flow_test.go, flow_test.go, internal/cmdreview/review.go, internal/cmdreview/findings.go, internal/cmdreview/findings_test.go, internal/cmdreview/review_test.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md]
created: 2026-12-23
id: FEAT-122
promoted_from: IDEA-030
status: implemented
title: flow review findings need severity gating or auto-filing
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# flow review findings need severity gating or auto-filing

## Summary

`spec flow` currently stops at review for any findings, so a bookkeeping nit
blocks the pipeline just like a correctness bug. Review reports carry
severity labels, but flow does not use them.

Add an **opt-in severity gate** for flow: low-only findings remain visible but
do not fail the flow; medium, high, or unclassifiable findings still stop it.
The default remains to stop on any findings. Automatic filing and an
implementation-agent fix pass are outside this feature.

## Motivation

Users need to distinguish issues that warrant immediate interruption from
minor follow-ups without losing the review report or silently treating an
uncertain review as clean. Reviewer-assigned severity is a judgment, not a
guarantee; the conservative default lets users choose whether to rely on it.

## Requirements

Addresses: REQ-028, REQ-045.

- Flow must retain its existing stop-on-any-findings behavior by default.
- An explicit flow option must allow a completed review with only
  unambiguously classified low findings to succeed while visibly reporting
  the findings and report path.
- Medium, high, missing, invalid, or ambiguous severity must not be treated
  as low. Review execution errors must remain failures regardless of policy.
- Standalone `spec review` behavior and exit statuses must remain unchanged.
- Update FEAT-119 in the same change: its current unconditional
  findings-fail requirement must describe the default and the opt-in
  exception without permitting review signals to be swallowed.

## Design

Add `spec flow --review-findings=stop|severity`, defaulting to `stop`.
Reject other values before executing stages. Document the option in flow
help and completion.

In `severity` mode, classify findings from the saved review report using
the review prompt's finding heading format,
`### <severity: high|medium|low> — <file:line> — <short title>`. Proceed
only when the review verdict is `findings`, at least one finding is
identified, and every finding is unambiguously low. A medium or high
finding, an unrecognized or malformed finding, a missing severity, or a
report that cannot be confidently classified fails closed as findings.
Severity mode requires a single valid verdict line at the end. The findings
body must be a flat list of those headings, each optionally followed by a
`reference:` line and a plain explanation paragraph. Text outside the list,
extra blocks, and alternate finding-like lines fail closed; severity is never
inferred from prose. Flow prompts the reviewer for this format when the
severity policy is selected.

Flow must distinguish a completed review with findings from an operational
review failure rather than suppressing errors generally. On the low-only
exception, print a clear warning, the findings verdict, and the saved report
path; do not present the review as clean. Preserve the report as usual.
Clean reviews and clean-tree skips retain their existing behavior.

There is no automatic filing, new configuration key, or fix-and-re-review
loop in this feature. Those options require separate decisions about
triage, failures, and re-review.

## Acceptance Criteria

- [x] Without the option, a findings verdict still fails flow and prints the
  report path; clean reviews and clean-tree skips behave as before.
- [x] With `--review-findings=severity`, a report containing one or more
  well-formed low findings and no other findings succeeds, prints a warning
  and the findings verdict, and identifies the retained report.
- [x] With that option, medium or high findings, mixed severities, missing
  or invalid labels, malformed or ambiguous finding-like content, no
  classifiable findings, and missing or invalid verdicts all fail closed
  with the report path available.
- [x] Review execution and report-writing failures remain failures under
  both policies; invalid option values fail before any stage executes.
- [x] Standalone `spec review` retains its existing verdict and exit-status
  contract. Flow help and completion expose the new option and values.
- [x] Tests cover the policy, report classification, warning and failure
  output, and unchanged standalone behavior. FEAT-119 is updated to
  describe the opt-in exception and continued visibility of findings.
