---
acceptance: satisfied
acceptance_agent: freehand
acceptance_at: 2026-12-23T19:11:27Z
covers: [main.go, probe_test.go, internal/cmdhelp/completion.go, internal/maintenance/pipelines.go, internal/maintenance/probe_test.go, internal/config/config.go, internal/cmddoc/help.go, README.md]
created: 2026-12-23
id: FEAT-121
promoted_from: IDEA-030
status: implemented
title: spec probe: configured status commands
type: feature
---

# spec probe: configured status commands

## Summary

Add a `probes:` configuration list and an explicit `spec probe` command for running repository-defined status commands. Probes stream information for a quick view of what is running or what state it is in; they do not interpret output as PASS, WARN, or FAIL verdicts.

For example:

```yaml
probes: [bun run scripts/status.ts, pm2 list]
```

`spec probe` is separate from `spec audit`, which classifies health-check results, and does not change `spec ps` or the repository health dashboard in `spec status`.

## Motivation

Useful status commands are often scattered across scripts and operational documentation. A configured list gives contributors one discoverable place to find and run them, without treating informational output as a health-check verdict or adding it to a verification gate.

## Requirements

This feature does not claim an existing project REQ. It adds an explicit, informational command; it must not change the behavior of `spec audit`, `spec verify`, or `spec check`.

## Design

- Add `probes:` as an ordered list of command strings, in flow or block form (FEAT-123). A repo value replaces the global value,
  including when the repo sets `[]`. Invalid syntax in the effective list
  fails `spec probe` and `spec config` but is not a verification gate.
- Run probes only when the user invokes `spec probe`. Execute them sequentially from the repository root, with the inherited environment and the same argument parsing as `audit:`. Do not invoke a shell implicitly; a probe that needs shell syntax must explicitly invoke one.
- Parse and validate the entire list before starting any probe. Report malformed command strings as configuration errors and exit nonzero without running any probes.
- Print a heading identifying each command before it starts. Stream its standard output to standard output and its standard error to standard error; do not buffer output until the command completes or label successful output with a verdict.
- Reuse the audit runner's per-command `agent_timeout`. A command that exits nonzero or times out is reported with its command and outcome, but is not treated as a verdict or as a reason for `spec probe` itself to fail. Continue with later probes.
- If a process cannot be started, report an actionable diagnostic, continue with later probes, and exit nonzero after the list has been attempted. Configuration, repository setup, and output errors also cause a nonzero exit. Respect cancellation rather than starting further probes after interruption.
- With no configured probes, print a concise message explaining how to configure `probes:` and exit successfully.
- Provide command help and document the configuration key and its execution semantics. Structured `--json` output is out of scope: streaming human-readable output is the initial interface. A raw mode for `spec audit` is also out of scope because probes have informational rather than audit-result semantics.

## Acceptance Criteria

- [x] A configured list runs in order from the repository root, and each command's stdout and stderr are streamed to their respective streams with a heading identifying the command.
- [x] Command strings use audit-compatible argument parsing, including quoted arguments, without implicit shell expansion.
- [x] A malformed command is reported before any probe runs, and the command exits nonzero.
- [x] A probe that exits nonzero or reaches `agent_timeout` is identified without a PASS/WARN/FAIL verdict; subsequent probes run and, absent another error, `spec probe` exits successfully.
- [x] A probe that cannot start is identified, later probes still run, and `spec probe` exits nonzero.
- [x] An empty or absent list produces configuration guidance and a successful exit; interruption stops further probes.
- [x] Help and configuration documentation describe how to configure and invoke probes, their timeout and exit behavior, and their distinction from audit.
- [x] Tests cover successful streaming, ordering, quoting, malformed configuration, nonzero exit, timeout, start failure, empty configuration, and cancellation. Existing audit and verification behavior remains unchanged.
