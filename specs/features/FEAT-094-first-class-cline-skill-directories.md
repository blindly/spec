---
created: 2026-12-10
id: FEAT-094
status: implemented
title: First-class cline skill directories
type: feature
covers: [internal/cmdskill/skill.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/skills/files.go, internal/skills/agents.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/registry.go]
---

# First-class cline skill directories

## Summary

`cline` gains entries in the agent skill-dir maps: repo installs target
`.agents/skills` and user installs `~/.agents/skills`, so `skill_agents:
[cline]` and `agent: cline` drive skill installation instead of warning.

## Motivation

Cline is a supported agent harness, but the skill-dir maps only cover
claude, devin, codex, and freehand — a `skill_agents` entry for cline warns
"no known skill dir" and produces no target. Since cline/cline#9074, Cline
natively scans the universal `.agents/skills/` (project) and
`~/.agents/skills/` (user) directories — the same repo dir codex/freehand
already use — so the mapping is a lookup entry, not a new convention.

## Requirements

Addresses: REQ-004, REQ-017

## Design

- `agentSkillDirs["cline"] = ".agents/skills"` — shared with codex/freehand.
- `agentGlobalSkillDirs["cline"] = ~/.agents/skills` — the universal user
  dir (unlike freehand, which keeps its own `~/.freehand/skills`).
- No other behavior changes: `unknownSkillAgents` stops warning for cline,
  repo and global target resolution pick the dirs up through the existing
  precedence, and legacy `.cline/skills` stays out of scope (Cline scans it
  itself for backward compatibility; spec installs to the canonical dir).

## Acceptance Criteria

- [x] `agent: cline` or `skill_agents: [cline]` yields `.agents/skills` as a
      repo install target with no unknown-agent warning.
- [x] Global skill targets include `~/.agents/skills` when cline is the
      configured or listed agent.
- [x] Existing agents' mappings and the default target set are unchanged.
