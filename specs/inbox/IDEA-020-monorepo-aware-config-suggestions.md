---
created: 2026-12-09
id: IDEA-020
status: new
title: Monorepo-aware config suggestions
type: idea
---

# Monorepo-aware config suggestions

## Notes

`spec describe` already detects manifests in subdirectories, but
`spec config suggest` mostly inspects root-level files. In a monorepo,
root manifests may be absent or only orchestrate workspace tasks while
real build/test/lint commands live under `web/`, `api/`, `services/*`, or
similar directories.

Possible shape: reuse the existing subproject detection to suggest
root-runnable commands for each detected component. Prefer native tool
flags over shell `cd` where available, such as `pnpm --dir web test`,
`npm --prefix web test`, `cargo test --manifest-path api/Cargo.toml`, or
`make -C service test`. Fall back to `sh -c 'cd dir && ...'` only when no
portable tool flag exists.

Questions to settle:

- How deep should subproject scanning go, and which directories stay
  excluded?
- When should workspace-level commands win over per-package commands?
- Should output group commands by subproject evidence or keep one flat
  lifecycle list?
- How does suggestion dedupe handle identical commands across many
  packages?
