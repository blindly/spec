---
created: 2026-12-23
id: FEAT-122
promoted_from: IDEA-030
status: draft
title: flow review findings need severity gating or auto-filing
type: feature
---

# flow review findings need severity gating or auto-filing

## Summary

`spec flow` currently stops at review for any findings, so a bookkeeping nit
blocks the pipeline just like a correctness bug. The review report carries
severity labels, but flow doesn't use them. The goal is to keep findings
visible and actionable without making every minor issue a failed flow.

Possible approaches:

- Gate on severity: stop for medium or higher; report and perhaps file low
  findings without failing.
- Add a `stop|warn|file` findings policy via a flag or config, with `file`
  creating triageable specs.
- Feed findings back to the implementation agent for a fix pass. This is a
  larger change and probably belongs in a separate spec.

Open questions: Can reviewer-assigned severity be trusted, and what happens
with missing or invalid labels? What should the default policy be? If filing
fails, should flow stop? Would a fix pass require re-review? Check how any
change affects FEAT-119's requirement that review signals not be swallowed.

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

TODO

## Acceptance Criteria

- [ ] TODO
