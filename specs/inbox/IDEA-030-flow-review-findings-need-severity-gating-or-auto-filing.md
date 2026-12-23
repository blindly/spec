---
created: 2026-12-23
id: IDEA-030
status: new
title: flow review findings need severity gating or auto-filing
type: idea
---

# flow review findings need severity gating or auto-filing

## Notes

Every `spec flow` run exits nonzero at the review stage because the review
agent almost always finds *something* — but the verdict is all-or-nothing:
a bookkeeping nit fails the pipeline exactly like a correctness bug. Recent
examples: an unchecked-checkbox nit and a `--print` display nit stopped
their flows identically to a real process-leak bug. The signal is right
(flow must not swallow findings) but the granularity is wrong.

The review report already carries severities (low/medium/…) — flow ignores
them.

Options:

- **Severity gate**: `verdict: findings` stops flow only at medium+; low
  findings are appended to the report and logged (e.g. as drafts in
  specs/inbox/) without failing the stage.
- **Findings policy**: `--on-findings=stop|warn|file` flag or config key,
  where `file` turns findings into triageable specs instead of a failure.
- **Remediation loop**: feed findings back to the implementation agent for
  one fix pass before declaring failure — turns flow into a fix loop;
  bigger change, probably its own spec.

Open questions: who assigns/trusts the severity (reviewer self-labels — can
it lowball?), does a re-review run after a remediation pass, and does this
need FEAT-119 contract changes (the "signal not swallowed" requirement
probably wants rewording rather than removal).
