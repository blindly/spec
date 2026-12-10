---
created: 2026-12-09
id: IDEA-023
status: refined
suggested_reason: This changes durable, user-visible config suggestion behavior and can be checked against representative repositories.
suggested_type: feature
title: Broader task runner detection for config suggest
type: idea
---

# Broader task runner detection for config suggest

## Notes

`spec config suggest` already looks at common manifests, CI commands, Makefiles, and hosting configs, but it can miss repository-owned task runners that define the commands maintainers actually use. That can leave suggestions incomplete or favor guessed ecosystem defaults over explicit entrypoints.

Broaden detection to consider:

- `.pre-commit-config.yaml` → `pre-commit run --all-files`, or possibly individual hook commands
- `Taskfile.yml` / `Taskfile.yaml` → named `task` targets
- `justfile` → named `just` recipes
- `tox.ini` and `noxfile.py` → `tox` and `nox` for verification
- `mise.toml` / `.mise.toml` → named `mise run` tasks
- Workspace manifests such as `pnpm-workspace.yaml`, where they provide useful context for commands

Prefer explicit, relevant tasks over guessed defaults, and cite the source file and task name so users can judge each suggestion. Detection should inspect repository files without executing their contents.

Still to settle:

- Which names map to build, verify, and `pre_commit`, including aliases and combined checks? Is shallow name matching enough, or should task contents influence the bucket?
- Should an unavailable runner suppress a suggestion or leave it visible with an annotation?
- How should runner evidence rank or combine with root Makefile and CI evidence, especially when they disagree?
- What workspace evidence is sufficient to suggest a command rather than merely provide context?
