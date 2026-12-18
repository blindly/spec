---
covers: [internal/config/config.go, internal/maintenance/pipelines.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/maintenance/build_test.go]
depends_on: FEAT-037
id: FEAT-046
status: implemented
title: spec build — run the build: command list
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

## Summary

`spec build` runs the `build:` list of command strings as plain argv. Like
`pre_commit:`, it does not support `verify:` path mappings. It is the
canonical "how do I build this repo" entrypoint.

## Design

- `build: [cmd, ...]` — global+repo scope, repo overrides global; plain
  argv per entry (splitArgs — quoting supported, no shell), same
  `agent_timeout` limit per command as the other check lists.
- `spec build` runs every entry in order with `── cmd` / `PASS`/`FAIL`
  output; all commands run even if one fails, exit is non-zero on any
  failure (shared `runChecks`, same as `spec verify`/`spec precheck`).
- No `build:` configured → friendly "No build commands configured"
  message, exit 0.
- Standalone: nothing invokes `build:` automatically. To gate on a
  successful build, put the build command in `verify:` or `pre_commit:`.

## Rationale

Third sibling of the lifecycle command lists. Separating build from
verify keeps semantics distinct — verify is "checks that must pass",
build is "produce artifacts" — and gives agents a discoverable build
entrypoint via `spec config keys`/`spec build` instead of guessing
per-repo build commands.

## Acceptance Criteria

- [x] `build:` parses as a global+repo list key (`spec config keys`)
- [x] `spec build` reports PASS/FAIL per command, non-zero on failure
- [x] unconfigured repos get the friendly no-op message
