---
covers: [internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/config/agent.go, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, internal/cmdspec/apply.go, internal/cmdspec/draft.go, internal/cmdspec/refine.go, internal/cmdconfig/configcmd.go, internal/config/config.go, internal/repo/persona.go, internal/repo/role.go, internal/cmdskill/skill.go, internal/cmdspec/worktree.go, internal/skills/agents.go]
created: 2026-12-05
id: FEAT-068
promoted_from: IDEA-004
status: implemented
title: Per-operation agent/model configuration
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Per-operation agent/model configuration

## Summary

Repositories can configure separate agent harnesses for design and implementation while retaining `agent` and `agent_cmd` as the base configuration. Spec selects the harness for each invocation according to the work that invocation performs and launches it non-interactively.

## Motivation

Some repositories need their strongest model during design, where a poor decision can survive implementation and verification. Others rely on human review at `spec accept` and reserve that model for implementation, where tool use and recovery from failed checks matter. Retry costs can outweigh savings from a cheaper model.

Users already make this distinction by running one harness interactively for some operations and configuring another for commands such as `spec apply` or `spec refine`. Two operation classes let Spec automate that choice without requiring users to keep an interactive session open or switch configurations by hand.

## Requirements

Addresses REQ-004.

- Use the **design** class for draft, refine, bootstrap analysis, and role, persona, and skill refinement.
- Use the **implementation** class for apply, including worktree apply.
- Use the **base** configuration for commit-message generation, advice, drift review, fact discovery, and config suggestions. Classify nested calls by their own purpose. A drift review triggered by apply uses the base configuration.
- Keep `commit_agent` a boolean. Preserve existing base behavior for repositories with no class settings.
- Show the effective launch, environment, and timeout in `spec config`, with their sources and without exposing secret values.

## Design

Both repository and global configuration accept these flat keys.

| Class | Named adapter | Custom command | Environment grants | Timeout |
| --- | --- | --- | --- | --- |
| Design | `design_agent` | `design_agent_cmd` | `design_agent_env` | `design_agent_timeout` |
| Implementation | `implementation_agent` | `implementation_agent_cmd` | `implementation_agent_env` | `implementation_agent_timeout` |

**Launch resolution.** Inspect the repository class pair before the global class pair. Within a pair, a non-empty command wins over a named adapter. A repository class adapter therefore wins over a global class command. A pair with both keys omitted is inherited. If a class pair contains an explicit `null` and neither key specifies a launch, stop class lookup and use base resolution for launch, environment, and timeout. This lets a repository clear a global class override. A non-empty sibling still selects a launch. Reject empty or whitespace-only launch strings and report the file and key.

Base invocations, fully inherited classes, and classes reset at launch
retain the legacy base merge. In that merge the repository overrides each
base key individually and the effective command wins over the effective
adapter. An invocation with class environment or timeout overrides and no
class launch checks the repository base pair before the global base pair.

**Environment and timeout.** Resolve each class field independently, checking the repository key before the global key. This allows a repository to tune a globally configured class or use class-specific settings with a base launch. An omitted key inherits the next class value. A `null` stops inheritance for that field.

- A class invocation starts with the minimal environment when it selects a class launch or has an explicit class environment setting. A class environment list supplies the entire set of extra grants. An empty list or `null` grants no extra variables. Explicit class grants resolve secret facts against the configured repository, including during worktree apply. An invocation using a base launch with both class environment keys omitted retains the base environment.
- An explicit class timeout uses the existing timeout format and validation. With both class timeout keys omitted, use the effective base timeout, if configured, and otherwise use the selected launcher’s default. An explicit class timeout of `null` selects the launcher’s default. Reject an empty timeout string.

**Harness behavior.** Named agents retain their adapter defaults except where the resolved environment, timeout, model, or effort settings apply. Users can supply model flags in a custom command, grant access to harness-supported environment variables, or use the structured `agents:` overlay from FEAT-072. The harness interprets its own model and effort settings; custom commands remain responsible for their complete launch flags.

**Configuration reporting.** `spec config` reports `harness`, `cmd`, `env`,
`timeout`, `model`, and `effort` under canonical `agents.<class>` labels for
base, design, and implementation (FEAT-073). Source annotations identify the
actual winning file and input key or the built-in default. The report shows
explicit `null` resets and environment variable names without values, and
identifies custom commands by source without printing their contents.

## Acceptance Criteria

- [x] With no class settings, each invocation retains its existing base launch, environment, and timeout behavior, and `commit_agent` remains a boolean.
- [x] Design and implementation commands invoke their configured harnesses non-interactively. Normal and worktree apply use the implementation configuration, and a drift review triggered by either uses the base configuration.
- [x] A repository class adapter beats a global class command. A command beats an adapter within the same pair. Omitted class launch keys inherit, and a repository class launch reset bypasses the global class settings.
- [x] Class environment grants replace lower-priority grants. An empty list or `null` passes only the minimal environment. A class launch with no class environment configured does the same. A class environment setting can also customize an invocation that uses a base launch.
- [x] Class timeouts resolve in repository-to-global order, inherit the configured base timeout when omitted, and use the selected launcher’s default when explicitly reset. Blank launch and timeout strings produce errors that identify the file and key.
- [x] `spec config` agrees with the settings observed by test harnesses for design, normal apply, worktree apply, and nested drift review. The report identifies winning keys and defaults without printing environment values or custom command contents.
