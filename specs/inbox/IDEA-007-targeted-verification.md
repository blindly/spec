---
created: 2026-12-05
id: IDEA-007
status: new
title: Targeted verification
type: idea
---

# Targeted verification

## Notes

Verification is currently repository-wide. Large repos need a way to run only the checks relevant to a spec or the current diff while keeping full verification as the final gate.

Possible shape: let verify entries carry path globs or metadata, then support `spec verify <id>` and `spec verify --changed`. Coverage data from `covers:` and git diff data could select applicable commands. The config format should remain backward compatible with plain command entries.

Open questions: object syntax in `verify:`, interaction with `pre_commit:` and `spec apply`, fallback behavior when no mapping matches, caching, and how clearly output must distinguish targeted from full verification.

