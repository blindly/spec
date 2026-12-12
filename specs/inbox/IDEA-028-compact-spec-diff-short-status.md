---
created: 2026-12-11
id: IDEA-028
status: new
title: Compact spec diff --short status
type: idea
---

# Compact spec diff --short status

## Notes

`spec diff` already reports per-file classification, covering specs, whether
the governing spec changed, uncovered behavior, and readiness — the spec-aware
analog of `git status`/`git diff --stat`. But its human output is verbose. For
quick orientation an agent or person wants one line per changed file, much like
`git status --short`, with spec context attached.

Add `spec diff --short`: one line per changed file (git-ish status letter plus
path) annotating whether covering specs changed or the file is uncovered, then
a trailing readiness line (`ready` or `blocked: <reason>`). Reuse the existing
`diffReport` data; no new detection. Keep `git status --short` as the right
tool for raw file dirtiness — this is the spec-aware complement, not a clone.

The managed skill should state the split explicitly: `git status --short` for
file-level worktree changes, `spec diff --json` (or `--short`) for spec-aware
orientation, and `spec status --json` for repo/spec health.
