---
covers: [internal/maintenance/pipelines.go, internal/maintenance/audit_test.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/cmdconfig/preset.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/config/config.go, README.md]
created: 2026-12-15
id: FEAT-117
promoted_from: IDEA-029
status: implemented
title: spec audit — configured non-gating health checks
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec audit — configured non-gating health checks

## Summary

Add an `audit:` config key and `spec audit` command, following the same
pattern as `build:`/`verify:`/`clean:`/`pre_commit:` — a repo-configured
list of commands run by the matching subcommand.

The semantic distinction from `verify` is the point: `verify` is a gate
(failures block apply/commit/done), `audit` produces *findings* — checks
too noisy for a gate but worth seeing: `govulncheck`, outdated-dep
reports, `spec drift`, docs staleness. Precedent: `npm audit`, `cargo
audit` — report, never block.

Naming decided: `audit` over `health` (health implies binary up/down)
and `doctor` (implies setup diagnostics, which `spec check`/`status`
already own). The trio reads: `check` = spec metadata valid, `verify` =
code passes the gate, `audit` = findings you should know about. Use
`spec probe` (FEAT-121) for informational status commands whose output
and exit status should not be classified as audit findings.

## Motivation

A repo has checks worth running that must never block anything:
vulnerability scans, outdated-dependency reports, `spec drift`, docs
staleness. Wiring them into `verify:` makes the gate noisy and trains
people to bypass it; leaving them unwritten means they never run. The
named-command-list pattern already exists (`build`, `verify`, `clean`,
`pre_commit`, `deploy`); `audit` is the missing non-gating member.

## Requirements

Addresses: REQ-043

- Requirement (a): `audit:` is a config list key (`global+repo` scope)
  holding command strings in flow or block form (FEAT-123). Invalid
  list syntax fails before any audit command runs. `spec audit` runs each
  valid entry from the repo root with `agent_timeout` per command and
  streams output. All commands
  run even after one reports a finding or fails — audit is not a
  dependent pipeline.
- Requirement (b): Each command is reported `PASS` (exit 0), `WARN`
  (non-zero exit — a finding; `npm audit`/`cargo audit` report findings
  this way), or `FAIL` (the command could not start or timed out — a
  broken check, distinct from a finding).
- Requirement (c): `spec audit` exits non-zero when any command reports
  a finding or fails to run, and prints a summary (`Audit clean.` or a
  findings/broken count). With no `audit:` configured it prints a hint
  and exits 0. No spec gate (apply, commit, done, push, release) ever
  invokes it — non-gating refers to wiring, not to masking the exit
  status.
- Requirement (d): `audit` is a presettable key — it joins the default
  `preset save` capture set alongside `build`/`verify`/`pre_commit`/
  `clean`/`deploy`/`skills`, and is not risk-gated (it shares the
  run-on-demand class with `build`/`verify`, not the external-effect
  class of `clean`/`deploy`).
- Requirement (e): The key is documented where the other command lists
  are: both config templates carry a commented `audit:` example, the
  `spec config` report prints it, help and completion know `spec audit`,
  and the README command table lists it.

Non-goals: `spec status` does not run or summarize audits; there is no
`--changed`/targeted mode (audits are whole-repo by nature); the
`audit:` value is plain argv like `build:` — no per-command `paths:`
mapping.

## Design

`cmdAudit` mirrors `cmdBuild`: `mustStore`, `loadConfig`, friendly no-op
when unconfigured, then a sibling runner `runAudit` — the same fork
`runPipeline` makes of `runCommandList`, differing only in per-command
labels: `exec.ExitError` ⇒ `WARN`, other run errors and timeouts ⇒
`FAIL`. Findings and failures both produce a non-zero return.

Config plumbing is the standard list key: `Config.Audit []string`, a
`ConfigKeys` entry (`global+repo`, `listSetter`), the `Report()` line,
`presetKeys` gains `"audit"`, both templates gain a commented example,
`main.go` dispatches `audit`, `completion.go` lists it, `help.go`
documents it, README's command table gets a row.

## Acceptance Criteria

- [x] `audit: [cmd, ...]` in config + `spec audit` runs every command,
      printing `PASS`/`WARN`/`FAIL` per entry and a summary; exits
      non-zero on any WARN or FAIL
- [x] A command exiting non-zero is reported `WARN` (finding), a command
      that cannot start is `FAIL` (broken)
- [x] Unconfigured `audit:` prints the hint and exits 0
- [x] No gate invokes audit; `verify`/`pre_commit` behavior unchanged
- [x] `spec config preset save` captures `audit` by default; a preset
      containing `audit:` applies without `--include-risky`
- [x] Templates, config report, help, completion, and README mention
      `audit:`/`spec audit`
