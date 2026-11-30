---
created: 2026-11-29
id: ADR-004
status: accepted
title: octofriend not a supported agent
type: adr
---

# octofriend not a supported agent

## Context

When adding harness support (FEAT-045's `agentSkillDirs` /
`agentGlobalSkillDirs` maps and the `agent:` adapter list), octofriend
was evaluated on two axes:

- **Skill dirs**: octo reads `.agents/skills` (repo) and
  `~/.config/agents/skills` (user) — verified in upstream source
  (`libocto/toolkits/skill/skills.ts`), so map entries were added.
- **Apply adapter**: `spec apply` needs a non-interactive agentic run —
  the equivalent of `claude -p` or `codex exec`. Octo has none. `octo`
  with no subcommand always enters the interactive TUI; the only
  headless call is `octo prompt <prompt>`, a bare model call with no
  toolkit — it emits prose but cannot edit files or run commands.
  `--unchained` only relaxes tool confirmation inside the TUI.

An adapter that silently produces no edits on `spec apply` is a
footgun: every other name in `knownAdapters` can actually apply
changes, so a text-only entry would be the one that breaks the
contract unnoticed.

## Decision

Do not support octofriend at either level: no `knownAdapters` entry,
and remove it from the skill-dir maps (v1.26.11-build-291920 added,
v1.26.11-build-291951 reverted). Users who want octo's skills can still
reach them via the raw-dir escape hatch (`skill_targets: [.agents/skills]`,
`skill_global_targets: [~/.config/agents/skills]`).

## Consequences

- The adapter list stays honest: every entry can run a real apply.
- `skill_agents: [octofriend]` warns "no known skill dir" — this is
  deliberate, directing users to `skill_targets:`.
- Revisit if octo ships a headless agent mode; re-adding is two map
  entries (`agentSkillDirs`, `agentGlobalSkillDirs`) plus one
  `knownAdapters` argv.
