---
created: 2026-12-09
id: IDEA-021
status: new
title: Selective config suggestion apply
type: idea
---

# Selective config suggestion apply

## Notes

`spec config suggest --apply` currently appends every fresh suggestion.
That is convenient when all suggestions are wanted, but it gives users no
way to accept only `build` while skipping `agent`, `deploy`, or another
key they disagree with.

Possible shape: add a selective apply interface such as
`spec config suggest --apply=build,verify`, `--skip deploy`, or an
interactive picker when stdout is a TTY. A preview mode could show the
exact config diff before writing. The cached scan can still be reused;
selection only filters which suggestions are written.

Questions to settle:

- Should selection be flag-based, interactive, or both?
- What happens when a selected key is already configured?
- Should `--apply` remain all-keys for compatibility, with a new flag for
  subsets?
- Does preview need a real diff renderer, or is printing the lines that
  would be appended enough?
