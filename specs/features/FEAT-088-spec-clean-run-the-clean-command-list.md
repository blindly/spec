---
covers: [internal/config/config.go, internal/maintenance/pipelines.go, internal/maintenance/args.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, clean_test.go, internal/maintenance/clean_test.go, internal/cmdreview/driftcmd.go]
created: 2026-12-09
depends_on: FEAT-046
id: FEAT-088
status: implemented
title: spec clean — run the clean command list
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec clean — run the clean command list

## Summary

`spec clean` runs a new `clean:` config key — a list of argv commands like
`build:` — as the canonical "how do I clean generated local state in this
repo" entrypoint. It gives each repo an explicit, discoverable way to remove
artifacts such as dependency directories, bytecode caches, or build output
without teaching spec built-in deletion heuristics.

## Motivation

Cleanup is repository-specific. One repo may need `rm -rf node_modules`,
another may remove Python bytecode caches, and another may have a
`make clean` target. Today users and agents either remember those commands
per repo or reach for broader destructive operations. A configured lifecycle
entrypoint makes the approved cleanup path visible and repeatable while
keeping the destructive policy in the repository's own configuration.

## Requirements

Addresses: REQ-029

- Cleanup commands are explicit repository or user configuration; spec never
  infers deletion targets from the detected stack.
- Cleanup runs only when the user invokes `spec clean`; it is not part of
  verification, commit, build, deploy, hook, or apply flows.
- Command execution follows the established lifecycle-list model so the
  behavior is predictable to users of `spec build` and `spec verify`.

## Design

### Configuration

Add a flat list key:

```yaml
clean: [rm -rf node_modules, sh -c 'find . -name "*.pyc" -delete']
```

The key is valid in global and repository configuration with the usual
repo-wins precedence; repo `clean: []` disables inherited cleanup.
Entries use the existing `splitArgs` argv format:
quoting is supported, no shell is implicit, and commands needing shell
behavior must opt in explicitly with `sh -c '...'`.

### Command behavior

`spec clean` runs configured entries from the repository root in order with
the configured `agent_timeout` applying to each command. Cleanup entries are
treated as independent best-effort operations, matching `spec build`. The
list is parsed before any command runs, so malformed quoting is rejected
without running cleanup. Once execution starts, spec reports each result
and keeps going after failures, returning non-zero if any command failed.
On success it prints `Cleanup complete.`

With no `clean:` entries configured, `spec clean` prints a friendly no-op
message naming the missing config key and exits zero.

### Safety boundaries

The command is intentionally explicit but not interactive. Running
`spec clean` is itself the user's confirmation, as with `make clean`; spec
does not add a prompt and rejects arguments other than help flags. In
return, spec never invokes configured cleanup automatically,
never guesses repository cleanup paths such as `node_modules` or
`__pycache__`, and does not provide a built-in delete-by-glob abstraction in
the first version. This boundary does not prohibit documented lifecycle
retirement of deterministic spec-owned transient files, such as review
reports after a successful commit (FEAT-095).

`spec config suggest` can propose evidence-backed cleanup entrypoints
(FEAT-089). Neither suggesting nor applying configuration runs cleanup;
`spec clean` remains the separate, explicit invocation.

### Surface area

Register `clean` in the configuration-key registry and effective-config
output, add `spec clean` to command dispatch and shell completion, and
document the key and command in command help, config templates, and the
README. Add focused tests in `clean_test.go`.

## Acceptance Criteria

- [x] `clean:` parses as a global+repo list key, appears in
  `spec config keys`, and is included in effective config output.
- [x] Repo `clean:` configuration overrides global `clean:` configuration.
- [x] `spec clean` with no configured entries prints a friendly no-op
  message and exits zero.
- [x] `spec clean` runs configured entries from the repository root in
  order, applies the configured timeout, reports each result clearly, and
  uses cleanup-specific success/failure wording.
- [x] A failing cleanup entry does not prevent later entries from running,
  and any failure makes the command exit non-zero.
- [x] Plain argv parsing has no implicit shell; an explicit `sh -c '...'`
  entry can perform shell-based cleanup.
- [x] `spec verify`, `spec precheck`, `spec build`, `spec deploy`, hooks,
  and `spec apply` do not invoke `clean:` entries automatically.
- [x] Command help, shell completion, config templates, and README document
  the explicit opt-in and safety boundaries.
- [x] Tests cover configured, unconfigured, failing, repo-override, and
  no-implicit-shell behavior.
