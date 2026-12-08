---
created: 2026-12-08
id: TASK-017
kind: bug
status: draft
title: install devin global skills in platform config dir
type: task
---

# install devin global skills in platform config dir

## Problem

Devin global skills are installed under `~/.config/devin/skills` on every
platform. That is correct for Linux and macOS only when the XDG default is in
use. Devin follows `$XDG_CONFIG_HOME/devin/skills` when set, and on Windows it
reads `%APPDATA%\devin\skills` instead. As a result, global and library skills
can be installed successfully by spec but never appear in Devin sessions.

## Plan

1. Resolve Devin's user skill directory with platform-specific logic:
   Windows uses `%APPDATA%` (falling back to `<home>\AppData\Roaming` when the
   variable is unavailable); other platforms use `$XDG_CONFIG_HOME` or
   `<home>/.config`.
2. Use that resolver everywhere spec installs, scans, protects, or imports
   Devin user-level skills.
3. Add regression coverage for Linux/macOS XDG behavior and Windows APPDATA
   behavior.
4. Update the living skill-management feature spec and generated config
   documentation so the path is described as platform-specific.

## Spec Impact

Not spec-neutral. Update FEAT-026, which defines the agent skill-dir mapping
for global library installs.

## Acceptance Criteria

- [ ] `agent: devin` and `skill_agents: [devin]` resolve user-level installs to
      `$XDG_CONFIG_HOME/devin/skills` when XDG is set and
      `~/.config/devin/skills` otherwise on Linux/macOS.
- [ ] On Windows they resolve to `%APPDATA%\devin\skills`, with a deterministic
      `<home>\AppData\Roaming\devin\skills` fallback when `%APPDATA%` is unset.
- [ ] Import discovery uses the same Devin user skill directory.
- [ ] FEAT-026 documents the platform-specific mapping.
- [ ] Regression tests cover the resolution rules and existing target behavior.

## Outcome

TODO: record what changed when the task is done.
