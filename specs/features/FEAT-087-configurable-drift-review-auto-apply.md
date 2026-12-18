---
covers: [internal/cmdspec/apply.go, internal/cmdhelp/completion.go, internal/config/config.go, internal/cmdreview/driftcmd.go, apply_drift_test.go, drift_docs_test.go, internal/cmdreview/drift_test.go, internal/cmdspec/apply_drift_test.go, internal/cmdweb/drift_test.go, internal/cmddoc/help.go, README.md]
created: 2026-12-09
depends_on: [FEAT-012, FEAT-043]
id: FEAT-087
status: implemented
title: Configurable drift review policy
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Configurable drift review policy

## Summary

Configure drift review with `drift_review: ask | auto | none`. The default
`ask` preserves confirmation before agent-proposed spec rewrites; `auto`
applies them without prompting; `none` skips automatic post-apply review
without disabling explicit review requests or drift detection.

## Motivation

Drift review is intentionally cautious because the agent rewrites living
documentation. Users who trust these rewrites may find repeated confirmation
pure friction, while others may prefer to review drift separately from
implementation. A short, explicit policy expresses these preferences more
clearly than the verbose boolean `drift_review_auto_apply`.

## Requirements

Addresses: REQ-014

## Design

### Configuration

- Replace `drift_review_auto_apply` with the enum key `drift_review`, valid
  in global and repository configuration with usual repo-wins precedence.
- Supported values are `ask`, `auto`, and `none`; omission defaults to `ask`.
  Reject unsupported values with a diagnostic naming the key and valid modes
  before launching a review agent. Do not silently interpret `yes` or `true`
  as modes.
- The superseded boolean is not retained as a compatibility alias. Remove
  it from parsing, effective config reporting, templates, and documentation.
  Users of that intermediate setting migrate `true` to `auto` and `false`
  to `ask`.
- Register the enum in the configuration registry so `spec config keys`
  documents its modes and `spec config` reports the effective policy.

### Review behavior

| Policy | Automatic post-apply review | Explicit `spec drift --review` |
| --- | --- | --- |
| `ask` (default) | Run; confirm stale rewrites | Run; confirm stale rewrites |
| `auto` | Run; apply stale rewrites without prompting | Run; apply stale rewrites without prompting |
| `none` | Skip | Run; confirm stale rewrites |

- Every review still prints the verdict, reason, and proposed body diff.
  Accurate verdicts automatically stamp `verified:`. Applied stale rewrites
  also stamp `verified:`; declined or unapplied proposals remain unchanged.
- Confirmation retains the existing `[y/N]` behavior. Without an interactive
  terminal, proposals requiring confirmation are shown but not applied.
- `none` disables only automatic post-apply agent review. It does not disable
  drift detection, warnings, coverage tracking, or explicit review requests.
- The policy never bypasses the separate confirmation for running bare
  `spec apply`.

### Invocation overrides

- `spec drift --review --yes` applies proposed rewrites regardless of policy,
  including `none`, because review was explicitly requested.
- `spec drift --review --no-auto-apply` restores confirmation for that run,
  overriding `auto`. It is mutually exclusive with `--yes`.
- `spec apply --no-review` skips post-apply review regardless of policy.
- `spec apply --yes` approves rewrites when post-apply review runs, but does
  not re-enable review disabled by `none`. It retains its separate meaning
  of approving the implicit implementation scope.
- Update FEAT-012, shell completion, README, command help, and config
  templates to describe the policy and override precedence.

## Acceptance Criteria

- [x] Omitted policy and explicit `ask` preserve confirmation for stale
  rewrites in direct and post-apply review.
- [x] `auto` applies stale rewrites without interactive input and stamps
  `verified:` in both direct and post-apply review.
- [x] `none` skips post-apply review without launching its agent, including
  under `spec apply --yes`; drift detection and warnings remain enabled.
- [x] Explicit `spec drift --review` still runs under `none`, confirming
  rewrites unless `--yes` is passed.
- [x] Repo configuration overrides global configuration for every mode.
- [x] Invalid policy values produce an actionable error before review-agent
  execution.
- [x] `--no-auto-apply` restores confirmation under `auto`; combining it with
  `--yes` is rejected.
- [x] `spec apply --no-review` skips post-apply review under every policy;
  the policy never bypasses bare apply's scope confirmation.
- [x] The old boolean is removed and its migration is documented; config
  listing/reporting, templates, help, README, and FEAT-012 use the enum.
- [x] Tests cover all modes, default and layered configuration, invalid
  values, noninteractive behavior, and invocation-override precedence.
