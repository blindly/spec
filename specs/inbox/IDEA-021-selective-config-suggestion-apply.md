---
created: 2026-12-09
id: IDEA-021
status: refined
suggested_reason: This adds user-visible CLI behavior for choosing which configuration suggestions to apply.
suggested_type: feature
title: Selective config suggestion apply
type: idea
---

# Selective config suggestion apply

## Notes

`spec config suggest --apply` appends every fresh suggestion. That is handy when they are all useful, but users cannot accept a suggested `build` command while leaving out an unwanted `agent` or `deploy` suggestion.

Let users choose which suggestions to write without editing the config afterward. Selection could filter the existing scan results, including cached results, rather than triggering a new scan. Existing configuration should remain safe from accidental replacement, and users should be able to see what will be written.

Open questions:

- Should selection use flags, an interactive picker on a TTY, or both? Non-interactive use needs a predictable path.
- Should bare `--apply` keep applying all fresh suggestions for compatibility? How should subsets and exclusions be expressed?
- What should happen for unknown keys, keys with no suggestion, or keys already configured?
- Is showing the exact lines to be appended enough for preview, or is a full diff worth the added complexity?
