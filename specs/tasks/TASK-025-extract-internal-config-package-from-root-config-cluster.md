---
created: 2026-12-13
id: TASK-025
kind: refactor
status: implemented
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

- [x] `Config` and its parsing/agent/verify code live in `internal/config`.
- [x] `internal/spec` does not import `internal/config` (no cycle); direction
      is config → spec.
- [x] No `Config` methods remain defined on a non-local type; root callers
      compile via a documented `type Config = config.Config` alias plus
      exported methods/fields.
- [x] `gofmt`, `go vet ./...`, targeted tests, and `spec validate` are clean;
      affected specs' coverage is migrated.

## Outcome

**Done.** The whole configuration subsystem now lives in `internal/config`
(stdlib + `internal/spec` only):

- `internal/config/config.go` — `Config` struct and defaults, all status/
  editor helpers, `LoadConfig`/parsing, `ConfigKeys` registry, structured-set
  writing, templates, init/set helpers, `Report`/`String`. Exported fields:
  `AgentFiles`, `ConfigIssues`, `VerifyErr`; `AgentConfigFile`/`ConfigKey`
  fields and `AgentSetting` (`Source`, `IsNull`) are exported.
- `internal/config/agent.go` — `AgentClass`, `AgentSetting(s)`,
  `AgentConfigFile`, structured-option resolution and description. Exported
  `AgentSettings` fields; `Editor`/`Report`/etc. methods preserved.
- `internal/config/verify.go` — verify-check model, parser, formatting,
  selection, globbing (slice 1, earlier).

Root keeps a thin layer: `config.go` (66 lines) aliases
`Config`/`configKey`/`agentClass`/... and wraps the free helpers the command
layer uses; `agentconfig.go` (7 lines) keeps `structuredClassName`. Because Go
forbids methods on aliased types, every root caller of the old unexported
methods/fields was migrated to the exported spellings (`statusesFor` →
`StatusesFor`, `agentSettings` → `AgentSettings`, `.agentFiles` →
`.AgentFiles`, etc.); this is mechanical, with no behavior change.

Verified `gofmt`, `go vet ./...`, `spec validate`, and targeted
config/agent/verify/web/skill/drift tests. Spec coverage was extended on the
config- and agent-focused features to the new `internal/config/*.go` paths.
