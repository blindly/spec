---
created: 2026-12-05
id: IDEA-007
status: refined
suggested_reason: This adds checkable verification behavior and configuration while preserving full verification.
suggested_type: feature
title: Targeted verification
type: idea
---

# Targeted verification

## Notes

Repository-wide verification can be slow in large repos, making it harder to get quick feedback while working on one spec or a small change. The goal is to run relevant checks sooner without treating a targeted pass as a substitute for full verification as the final gate.

One possible shape is to let `verify:` entries include path globs or other metadata, while keeping existing plain command entries working. `spec verify <id>` could use a spec’s `covers:` data to select checks; `spec verify --changed` could use git diff paths. Output should make it clear which mode ran, what was selected or skipped, and whether full verification is still needed.

Questions to settle: What should the object syntax look like, and how do unmapped commands behave? Which diff should `--changed` use, including staged and untracked files? What happens when nothing matches or coverage is missing: warn, fail, or run everything? How should targeted checks interact with `pre_commit:` and `spec apply`? Is caching useful, and how would it avoid stale results?
