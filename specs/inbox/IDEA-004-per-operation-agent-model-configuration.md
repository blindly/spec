---
created: 2026-12-05
id: IDEA-004
status: refined
suggested_reason: This adds durable, testable behavior for configuring and inspecting how agent operations launch.
suggested_type: feature
title: Per-operation agent/model configuration
type: idea
---

# Per-operation agent/model configuration

## Notes

Today, one `agent` or `agent_cmd` serves every agent call. Some repos want a stronger model for refine because a design mistake can survive implementation and verification. Others trust the human review at `spec accept` and save their strongest model for apply, where the agent has to edit code, use tools, and recover from failed checks. A cheaper model may also take more retries, so cost savings depend on the workload. Either way, commit messages and advice are good candidates for a faster model.

The goal is to let users choose a harness, environment, and timeout for each kind of agent work. A named `agent` keeps the built-in adapter defaults. An `agent_cmd` can carry harness-specific model flags, and `agent_env` can pass variables the harness supports. Keep model names and flag handling out of `spec` in v1.

- **Config shape and scope.** Lean toward a map so `commit_agent` stays a boolean. Cover design work (draft and refinement), apply, commit messages, and advice in v1. Decide where fact discovery, config suggestions, and drift review belong. A nested drift review should resolve by its own purpose so it can use a different launch configuration from apply.
- **Precedence.** Treat `agent` and `agent_cmd` as a pair at each level. Try repo operation settings, global operation settings, repo defaults, then global defaults. Within the winning pair, the command takes precedence. That lets a repo’s explicit refine adapter beat a global refine command. Decide how omitted, null, and empty values affect fallback, including how a repo can clear an inherited override.
- **Environment and timeout.** Preserve current behavior for unconfigured operations. Give a configured operation the minimal environment by default, with an explicit `agent_env` list that replaces inherited grants. Choose a timeout fallback and define what an explicit reset does.
- **Visibility.** Have `spec config` show the winning source file and key for each operation’s launch, env, and timeout without printing secret values. Check every agent entry point, including nested calls and worktree apply, so the reported configuration matches what actually runs.

Granularity decision (2026-12-05): per-operation keys are too much. Use two purpose classes — design and implementation — with the base `agent`/`agent_cmd` as the implicit third class everything else falls through to.

- implementation: apply (including worktree apply)
- design: draft, refine, bootstrap analysis, role/persona/skill refinement
- base fallthrough: commit messages, advise, drift review, fact discovery, config suggest

Rationale: both allocation theories are two-valued by construction — users think in phases, not in twelve command names. Two classes collapse the resolution matrix to three pairs × two layers, make `spec config` introspection tractable, shrink the credential-leak surface, and eliminate the `commit_agent` bool collision entirely (no commit-specific key exists, so flat keys work and no map is needed). Cheap small-talk operations (commit, advise) fall through to base — an acceptable loss because apply dominates token spend and commit messages are a rounding error. Narrow now, widen later: adding a third explicit class or a command-specific key is back-compatible; collapsing a wide design is not.

Config shape returns to flat keys: `design_agent`/`design_agent_cmd`, `implementation_agent`/`implementation_agent_cmd`, plus per-class `agent_env`/`agent_timeout` replacement semantics. Debatable boundary: drift review is spec-judgment work but lightweight and often runs right after apply — assigned to base unless usage feedback says otherwise. Nested operations inside apply (post-apply drift review) need a defined resolution: their own class or the invoking command's.
