---
created: 2026-12-05
id: IDEA-004
status: refined
suggested_reason: This adds user-visible agent selection with observable precedence, environment, timeout, and reporting behavior.
suggested_type: feature
title: Per-operation agent/model configuration
type: idea
---

# Per-operation agent/model configuration

## Notes

Today, one agent configuration serves every call. Some repos want their strongest model for design because a bad decision can survive implementation and verification. Others rely on human review at `spec accept` and save that model for apply, where tool use and recovery from failed checks matter. A cheaper model can also cost more if it needs more retries.

Give repos two optional overrides, design and implementation, and keep `agent` and `agent_cmd` as the base. Design covers draft, refine, bootstrap analysis, and role, persona, and skill refinement. Implementation covers apply, including worktree apply. Commit messages, advice, drift review, fact discovery, and config suggestions use the base. Resolve each call by its own purpose, so a drift review launched by apply still uses the base.

Use flat keys such as `design_agent`, `design_agent_cmd`, `implementation_agent`, and `implementation_agent_cmd`, with matching `_agent_env` and `_agent_timeout` keys. Keep `commit_agent` a boolean. Named agents keep their adapter defaults. Users can pass model flags through the command or harness-supported variables through the environment. Spec leaves model selection and flag interpretation to the harness.

Resolve the launch pair in this order: repo class, global class, repo base, global base. A command wins over a named agent within the same pair. That lets a repo’s explicit design adapter beat a global design command. Calls with no class override keep today’s behavior. A configured class starts with the minimal environment, and an explicit class environment list replaces inherited grants.

Still open: how to clear a global class override in one repo, what omitted, null, and empty values mean for each setting, and whether an unset class timeout should use the base timeout or the adapter default. An empty environment list should explicitly grant no extra variables.

Have `spec config` show the winning file and key for launch, environment, and timeout for each class without revealing secret values. Check that the report matches what actually runs, especially for worktree apply and nested drift review.
