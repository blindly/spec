---
created: 2026-12-09
id: IDEA-024
status: new
title: Semantic config suggestion dedupe
type: idea
---

# Semantic config suggestion dedupe

## Notes

Current dedupe is exact-string based, so equivalent commands can appear
from multiple evidence sources or in equivalent package-manager forms.
Examples include `npm test` versus `npm run test`, `pnpm test` versus
`pnpm run test`, and the same `go vet ./...` found in both CI and manifest
fallbacks.

Possible shape: normalize commands into a conservative canonical form for
comparison while preserving the strongest human-readable command in the
output. Only normalize forms known to be equivalent; flags, paths, and
extra arguments should prevent dedupe.

Questions to settle:

- Which package-manager spellings are guaranteed equivalent?
- Should canonicalization prefer the CI spelling, package-manager-native
  spelling, or shortest spelling?
- How are environment assignments and path prefixes compared?
- Is dedupe only within one key, or should the same command in two keys be
  allowed when the semantics genuinely differ?
