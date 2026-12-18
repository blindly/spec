---
covers: [internal/cmdreview/acceptance.go, internal/cmdreview/acceptance_test.go, internal/cmdspec/apply.go, internal/config/config.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-11
id: FEAT-108
promoted_from: IDEA-008
status: implemented
title: Independent post-apply acceptance review
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Independent post-apply acceptance review

## Summary

`spec apply` reports what an agent did, but an agent can mark a spec
implemented while missing requested behavior or with weak verification. After
each successful explicit apply, an independent acceptance reviewer now compares
the target spec's acceptance criteria with the actual diff (and the
verification result) and records a structured verdict — `satisfied`,
`unsatisfiable`, or `failed` — with evidence. It also backs a standalone
`spec acceptance <id>` review.

## Motivation

Implemented status proves an agent *said* it was done; it does not prove the
acceptance criteria were met. The existing post-apply drift review is a
different question — are other living specs now stale? — and the general
`spec review` judges a diff against every relevant spec, not one target's
criteria. When an agent under-delivers, the gap surfaces late: at commit,
at release, or in production.

An independent pass over the target criteria catches that early. It must be
advisory by default (a reviewer model can be wrong), must never silently
rewrite work, and must leave an auditable verdict on the spec so a human can
see why a change was accepted.

## Requirements

Addresses: REQ-036

## Design

### Policy and independence

Config key `acceptance_review: ask | auto | off` (default `ask`), mirroring
`drift_review`. The reviewer runs on the **review agent class**
(`review_agent`, falling back to the base agent), not the implementation agent,
so a different model/command provides an independent opinion. `off` disables
the post-apply pass; the standalone command still works.

- `ask` (default): after a spec reaches `implemented` and verify passes,
  prompt `[y/N]` before reviewing. `spec apply --yes` approves the review
  without prompting, even when stdin is non-interactive. Without `--yes`,
  non-interactive applies skip with a note pointing to `acceptance_review: auto`.
- `auto`: review without prompting.
- `off`: never review automatically, even with `--yes`.

A non-`satisfied` verdict is **advisory**: it does not un-set `implemented`,
does not fail the apply, and never edits code. It is recorded and reported so
the human approval/commit step sees it.

### Evidence given to the reviewer

For target spec `s`, the prompt includes the full spec body (acceptance
criteria prominent), the run's changed files, the reviewable diff (the same
collector/truncation as `spec review`), the verify outcome, and any apply
detail. The repo role/context is appended when configured. The reviewer is
told to ground each finding in a specific criterion.

### Output contract

The reviewer ends with exactly one line:

```
acceptance: satisfied
acceptance: unsatisfiable
acceptance: failed
```

- `satisfied` — every criterion is met/deferred with justification.
- `unsatisfiable` — a criterion cannot be verified from the diff/evidence
  (e.g. no test, manual step, or evidence predates the run).
- `failed` — a criterion is demonstrably not met.

A missing verdict is recorded as `failed` with the raw output preserved, and
warned about — never mistaken for success. The parser takes the last verdict
line, like the review verdict.

### Recording

The verdict is written into the target spec's frontmatter (tool-owned keys):
`acceptance:` (verdict), `acceptance_at:` (RFC3339 UTC timestamp),
`acceptance_agent:` (reviewer name). The full reviewer output is written to a
gitignored report under `.spec/tmp/acceptance/` and its path recorded in the
command output, so evidence survives without bloating the spec. A re-review
overwrites the recorded verdict.

### Commands and flow

- `spec acceptance [--base <ref>] [--json] <id>…` — review named implemented
  specs against the current diff (default working tree, or commits since
  `--base`). Missing/unimplemented ids are refused. Prints verdict + report
  path; exits non-zero when any verdict is not `satisfied` (so CI can gate).
  `--json` emits the ADR-006 object (`id`, `verdict`, `agent`, `report`,
  `criteria_level` findings) — carries the request echo.
- Post-apply: after `applyOutcome` returns ok and before the drift review,
  honor the policy, run per successful target, record, and print one line per
  verdict. `--no-review` skips it alongside drift review, even with `--yes`.
  The review agent is resolved once; if absent, auto-review is skipped with a
  note, never an error.
  In `spec flow`, approval of the full plan also approves `ask`-policy
  acceptance review; `off` still disables it.

### Non-goals

No code rewriting, no status rollback, no blocking gate by default, no new
agent class (reuses review). Not a replacement for `spec review` (diff-wide)
or drift review (other specs' staleness).

## Acceptance Criteria

- [x] `acceptance_review: ask|auto|off` is parsed, validated, and documented;
      default `ask`; invalid values join the existing config issues.
- [x] A successful explicit apply under `ask` with `--yes` reviews without
      prompting, even when non-interactive. Without `--yes`, `ask` prompts
      interactively and skips with a note when non-interactive. `auto` reviews
      without prompting; `off` and `--no-review` skip it even with `--yes`.
- [x] The reviewer runs on the review agent class, receives the spec criteria,
      diff, changed files, and verify outcome, and its verdict is parsed from
      the last `acceptance:` line.
- [x] Verdicts are recorded as `acceptance`/`acceptance_at`/`acceptance_agent`
      frontmatter plus a gitignored report file, and a non-satisfied verdict
      is advisory (does not unset `implemented` or fail apply).
- [x] `spec acceptance [--base] [--json] <id>…` reviews implemented specs,
      refuses others, reports verdict + evidence path, and exits non-zero on
      any non-satisfied verdict; `--json` follows ADR-006.
- [x] Help, completion, README, and the managed `spec` skill document the
      policy, command, and advisory nature of the verdict.
