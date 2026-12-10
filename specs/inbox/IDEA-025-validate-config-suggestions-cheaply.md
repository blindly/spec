---
created: 2026-12-09
id: IDEA-025
status: refined
suggested_reason: This changes durable user-facing suggestion and apply behavior with outcomes that can be checked.
suggested_type: feature
title: Validate config suggestions cheaply
type: idea
---

# Validate config suggestions cheaply

## Notes

`spec config suggest` can produce commands that look plausible from repository files but fail immediately: a package script may be missing, a Makefile target may not exist, or a binary may not be available. Running suggestions to test them would be slow and potentially unsafe.

Explore cheap, non-executing checks before suggestions are shown or applied. These could compare recognized script and target references with their source files, look for the first executable on PATH or in known project-local or tool-manager shims, and detect malformed `sh -c` quoting. Keep the checks conservative: dynamic commands, generated targets, environment activation, and tools supplied by `mise` or `direnv` can make a valid command look missing. An inconclusive check should not be presented as proof that a command is broken.

Open questions:
- Should results be hidden, shown as warnings, or included in the reason field? How should definite failures differ from unknowns?
- When should `--apply` refuse a suggestion, and should users be able to override that refusal?
- Which checks are reliable across environments, and which should be left out rather than guessing?
- Should `spec check` reuse any of these checks for already-written config, given that the environment may have changed?
