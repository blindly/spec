---
created: 2026-12-09
id: IDEA-020
status: refined
suggested_reason: This changes durable, user-visible suggestion behavior with outcomes that can be checked against representative monorepos.
suggested_type: feature
title: Monorepo-aware config suggestions
type: idea
---

# Monorepo-aware config suggestions

## Notes

`spec describe` already detects manifests in subdirectories, but `spec config suggest` mostly looks at the root. In a monorepo, that can miss the commands people actually use in `web/`, `api/`, or `services/*`, or suggest only a root orchestrator that doesn’t cover every component.

The goal is to reuse subproject evidence to suggest useful build, test, and lint commands that run from the repository root. Prefer native directory flags where available, such as `pnpm --dir web test`, `npm --prefix web test`, `cargo test --manifest-path api/Cargo.toml`, or `make -C service test`. Use a safely quoted `sh -c 'cd dir && …'` fallback only when needed. Suggestions should be based on observed scripts or targets, not assume every component supports every lifecycle command.

Still to settle:

- How deep should scanning go, which generated, dependency, or hidden directories stay excluded, and should it match `spec describe` exactly?
- When does a root workspace command cover the components well enough to win over individual commands? How should partial coverage be shown?
- Should suggestions stay in one flat lifecycle list or be grouped by component and evidence?
- How should deduplication distinguish genuinely redundant commands from similar commands for different packages, without producing an overwhelming list?
