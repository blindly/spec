---
covers: [internal/cmdskill/skill.go, internal/cmdcheck/check.go, internal/cmdskill/skill_tracked_test.go, internal/cmdskill/skill_tracked_integration_test.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/skills/registry.go]
created: 2026-12-11
id: FEAT-101
promoted_from: IDEA-016
status: implemented
title: Detect tracked generated skill installs
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Detect tracked generated skill installs

## Summary

Generated skill targets such as `.devin/skills/`, `.claude/skills/`,
`.agents/skills/`, and configured `skill_targets:` are install output;
`.spec/skills/` is repo-owned source and should stay committed. Older repos
may still track copied installs because adding a `.gitignore` rule does not
remove files from Git's index. `spec check` and `spec sync` detect tracked
paths under generated targets and print actionable, target-specific
guidance, without touching the Git index.

## Motivation

A generated install that stays tracked keeps showing up in commits and
diffs even after sync switches to symlinks, and it drifts from its source in
the index. Detection needs to be advisory: copying can be a deliberate
fallback, so a repo should be told about the condition and how to fix it,
not have its staged work silently changed.

## Requirements

Addresses: REQ-017 (skill library management) and REQ-019 (shell/agent
integration hygiene).

## Design

### Detection

`trackedGeneratedSkills(root, targets)` runs `git ls-files` (respecting
`.gitignore` exclusions) and returns the tracked paths that fall under a
generated target directory. It:

- skips everything when Git is unavailable or `root` is not a work tree (no
  false signal; commands stay usable outside Git).
- ignores targets outside the repository and targets that resolve to
  repo-owned source (`.spec/skills/`), matching the source-vs-install
  distinction.
- reports paths once, sorted, relative to the repo root.

### Surfaces

- `spec check` (repo/all scope) prints a `WARN` per detected target group
  with the fix: review with `spec skill diff <name>`, then
  `git rm -r --cached <paths>` and keep `.spec/skills/` tracked. It warns,
  never fails: a tracked copy is not necessarily a broken install.
- `spec sync` reports the same condition after a normal sync, without
  changing the index, so users see it at the moment they regenerate installs.
- `spec help skill`/README explain the source-vs-install distinction.

## Acceptance Criteria

- [x] `spec check` warns (does not fail) when tracked files exist under a
  generated target, naming the paths and the `git rm -r --cached` fix.
- [x] `spec sync` reports the same condition without modifying the Git index.
- [x] Detection is silent when Git is unavailable or the directory is not a
  work tree, and never flags `.spec/skills/`.
- [x] Targets outside the repo are ignored; detection is deterministic and
  sorted.
- [x] Help/README document source (`specs/`) vs install output.
