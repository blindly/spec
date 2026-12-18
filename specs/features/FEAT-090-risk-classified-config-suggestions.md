---
created: 2026-12-10
id: FEAT-090
promoted_from: IDEA-028
status: implemented
title: Risk-classified config suggestions
type: feature
depends_on: [FEAT-051, FEAT-089]
covers: [internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md]
---

# Risk-classified config suggestions

## Summary

Show advisory expected-effect classes for config suggestions, and exclude
higher-risk entries from bulk application unless the user explicitly passes
`spec config suggest --apply --include-risky`. Applying configuration never
executes the suggested commands.

## Motivation

Checks, builds, deployment, cleanup, and agent selection have different
expected effects. Evidence that an entrypoint exists is not evidence that
it is safe. A visible classification and explicit opt-in make that distinction
clear without trying to prove arbitrary repository commands safe.

## Requirements

Addresses: REQ-020

## Design

- Derive class and explanation locally on every display/application, including
  cached and agent-origin suggestions. Do not trust agent-supplied risk labels
  or persist classifications that could become stale in the cache.
- Classify by config key: `verify`/`pre_commit` are `checks` (expected checks,
  commands may still have side effects); `build` is `local-write` (produces
  local artifacts); `clean` is `destructive` (may delete files);
  `deploy`/`release` are `external` (may publish or affect external systems);
  `agent` is `automation` (enables later agent execution). Unknown keys are
  `unknown` and require the same opt-in as higher-risk classes.
- These are expected effects by key, not command safety analysis. Do not
  label any command safe, execute scripts to classify them, or infer safety
  from command names. Explain that wrappers and misleading commands can have
  effects beyond their class. Command-text analysis is out of scope.
- Show the class and its short explanation alongside each fresh suggestion,
  retaining existing provenance. Print a general advisory that all commands
  require review and applying config does not execute the suggestions.
- Bare `--apply` appends only unset `checks` and `local-write` entries.
  Report every skipped higher-risk key and how to include it. This behavior
  is identical in interactive and noninteractive use; no new prompts.
- `--include-risky` is valid only with `--apply`. With both flags, append all
  unset suggestions, including higher-risk entries, after normal evidence
  validation. It is explicit approval to configure, not execute, commands.
- Preserve existing config and cleanup evidence revalidation. Never overwrite
  configured keys, including disabled `clean: []`. Existing configured commands
  are not reclassified or changed by applying suggestions.
- Preserve skipped candidates in the cache after partial apply so a follow-up
  opted-in apply can reuse the scan. Recheck effective config each time. If
  nothing is eligible, do not modify config or consume the cache. Fully
  consumed scans retain existing cache deletion semantics.
- Update FEAT-051 and FEAT-089 to describe the stronger apply gate, plus help,
  README, and shell completion. No generic selective-key apply interface is
  introduced by this feature.

## Acceptance Criteria

- [x] Every supported key and unknown-key fallback has a deterministic class
  and explanation; output retains evidence and disclaims safety guarantees.
- [x] Default apply skips destructive, external, automation, and unknown
  candidates, names them, and writes only eligible unset entries.
- [x] Explicit opted-in apply includes higher-risk candidates without running
  their commands; `--include-risky` without `--apply` fails with usage guidance.
- [x] Partial apply preserves skipped candidates; a subsequent opted-in apply
  reuses them without rerunning the agent or duplicating configured entries.
- [x] All-skipped apply leaves config and cache untouched; fully consumed
  apply deletes the cache.
- [x] Agent/cache origin cannot downgrade classifications, and cleanup evidence
  is still revalidated before display or application.
- [x] Existing config, disabled cleanup, and idempotent apply remain intact.
- [x] Tests, living specs, README, help, and completion describe the new gate.
