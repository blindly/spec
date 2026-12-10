---
created: 2026-12-09
id: IDEA-023
status: new
title: Broader task runner detection for config suggest
type: idea
---

# Broader task runner detection for config suggest

## Notes

Suggestion detection covers common manifests, CI commands, Makefiles, and
hosting configs, but misses several repository task systems that already
encode lifecycle commands.

Candidate evidence sources:

- `.pre-commit-config.yaml` → `pre_commit: [pre-commit run --all-files]`
  or extracted hook commands
- `Taskfile.yml` / `Taskfile.yaml` → `task build`, `task test`, `task lint`
- `justfile` → `just build`, `just test`, `just lint`
- `tox.ini` → `tox` for verification
- `noxfile.py` → `nox` for verification
- `mise.toml` / `.mise.toml` tasks → `mise run <task>`
- workspace manifests such as `pnpm-workspace.yaml`

Detection should prefer explicit tasks over guessed ecosystem defaults and
cite the file and task name as evidence.

Questions to settle:

- Which target names map to build, verify, and pre_commit?
- Is shallow name matching enough, or should task contents influence the
  bucket?
- Should missing task-runner binaries suppress the suggestion or only
  annotate it?
- How do runner suggestions interact with root Makefile and CI evidence?
