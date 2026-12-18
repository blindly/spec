---
covers: [internal/config/config.go, internal/maintenance/pipelines.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/maintenance/deploy_test.go]
depends_on: FEAT-046
id: FEAT-047
status: implemented
title: spec deploy — run the deploy: pipeline
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

## Summary

`spec deploy` runs a new `deploy:` config key — the fourth lifecycle
command list (after `verify:`, `pre_commit:`, `build:`) — as the
canonical "how do I deploy this repo" entrypoint.

## Design

- `deploy: [cmd, ...]` — global+repo scope, repo overrides; plain argv
  per entry (splitArgs, no shell), `agent_timeout` per command.
- **Pipeline semantics**: unlike the check lists, deploy steps are
  dependent, so `spec deploy` stops on the first failure — step N+1
  never runs after step N fails (`runPipeline`, vs `runChecks` which
  runs all for a complete report). Steps report `── cmd` / `OK`.
- No `deploy:` configured → friendly no-op message, exit 0.
- Standalone: nothing invokes `deploy:` automatically. To build first,
  put the build command (or `spec build`) as the first deploy entry.

## Rationale

A deploy is an ordered sequence of dependent steps — running later
steps after a failed one risks partial deployment. The check lists'
run-all-report-all semantics are wrong here, hence a separate
`runPipeline` helper rather than reusing `runChecks`.

## Acceptance Criteria

- [x] `deploy:` parses as a global+repo list key (`spec config keys`)
- [x] `spec deploy` runs steps in order, stops on first failure
- [x] unconfigured repos get the friendly no-op message
