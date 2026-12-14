---
created: 2026-12-13
id: TASK-025
kind: refactor
status: proposed
title: Extract internal/config package from root Config cluster
type: task
depends_on: [FEAT-111]
---

# Extract internal/config package from root Config cluster

## Problem

`Config` and its loaders are the last large cluster to leave the root
`package main` under FEAT-111, but they cannot move the way `Spec`/`Store`
did: Go forbids defining methods on an aliased type, so a partial "move the
struct, alias it" approach fails. `Config` has 13 methods split across
`config.go` and `agentconfig.go`, embedded field types (`agentConfigFile`,
`agentSetting`/`agentSettings`, `verifyCheck`), and ~60 call sites across 11
root files that also read several private fields (`agentFiles`,
`configIssues`, `verifyErr`, and inner `raw`/`command`/`paths`). It is one
cohesive ~1,400-line subsystem and must move as a unit.

## Plan

1. Create `internal/config` (not `internal/spec`) — config parsing and agent
   settings are not domain-model concerns and would bloat `internal/spec`.
2. Move the `Config` struct, defaults, status helpers, `String`/`report`,
   `editor`, `validStatus`; the agent-settings cluster
   (`agentClass`, `agentSetting`, `agentSettings`, resolution); and
   `verifyCheck` + `loadConfig`/`configKeys`/`setConfigKey`/`init*Config`
   parsing.
3. Export the fields root command code reads (`AgentFiles`, `ConfigIssues`,
   `VerifyErr`) and the embedded types that remain referenced.
4. Convert root callers of `Config` methods (`statusesFor`, `isDone`,
   `editor`, `agentSettings`, `report`, …) either to exported methods on the
   moved type or free functions; update all ~60 call sites.
5. Keep a thin `type Config = config.Config` alias only if it avoids churn;
   otherwise qualify the moved type at call sites.
6. Verify with `gofmt`, `go vet ./...`, targeted config/agent/verify tests,
   then `spec validate` and `spec drift`.

## Spec Impact

No behavior change; spec-neutral for shipped functionality. Advances
**FEAT-111** (organize Go source into cohesive packages): completes the core
package extraction started by the frontmatter/`Spec`/`Store` slices. Update
FEAT-111's phase list to record `internal/config` as its own phase.

## Acceptance Criteria

- [ ] `Config` and its parsing/agent/verify code live in `internal/config`.
- [ ] `internal/spec` does not import `internal/config` (no cycle); direction
      is config → spec where needed, or none.
- [ ] No `Config` methods remain defined on a non-local type; root callers
      compile via exported methods/fields or a documented alias.
- [ ] `gofmt`, `go vet ./...`, targeted tests, `spec validate`, and
      `spec drift` are clean; affected specs' coverage is migrated.

## Outcome

In progress, executed in slices. **Slice 1 (verify subsystem) is done:**

- Added `internal/config/verify.go` containing the verify-check model
  (`VerifyCheck`, `ConfigIssue`), the verify-list parser
  (`ReadVerifyConfig` and its helpers), formatting (`FormatVerifyChecks`),
  selection (`SelectVerifyChecks`, `VerifyCommands`), and glob matching
  (`GlobsOverlap`).
- Root `verify.go`, `verifyconfig.go`, and `config.go` now alias
  `verifyCheck`/`configIssue` to the package types and delegate; the duplicate
  implementations were removed. `readVerifyConfig`/`formatVerifyConfig` remain
  as thin wrappers for existing call sites.
- Root `splitArgs`/`unquote` are still local; the package carries its own
  copies (acceptable short-term, revisit when the agent config cluster moves).
- Added `internal/config/verify_test.go` covering parsing, formatting
  round-trip, glob overlap, and selection.
- FEAT-098 coverage extended to `internal/config/verify.go` and its test.

Remaining slices: move the `Config` struct, `loadConfig`/parsing,
status/editor helpers, and the agent-settings cluster; export the fields root
reads (`AgentFiles`, `ConfigIssues`, `VerifyErr`); migrate the ~60 call sites.
