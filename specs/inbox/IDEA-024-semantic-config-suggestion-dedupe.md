---
created: 2026-12-09
id: IDEA-024
status: refined
suggested_reason: This changes durable, user-visible behavior for config suggestions and can be checked with equivalent and non-equivalent command examples.
suggested_type: feature
title: Semantic config suggestion dedupe
type: idea
---

# Semantic config suggestion dedupe

## Notes

Config suggestions currently dedupe commands by exact string, so the same check can appear more than once when evidence comes from different sources or uses different spellings. Examples include `npm test` versus `npm run test`, `pnpm test` versus `pnpm run test`, and `go vet ./...` found in both CI and manifest fallbacks.

Compare suggestions using a conservative canonical form while keeping a useful original spelling in the output. Only merge commands whose equivalence is known; when in doubt, keep both. Flags, paths, extra arguments, environment assignments, and shell syntax may change behavior and need careful handling.

Open questions:

- Which package-manager spellings are actually equivalent, including argument forwarding and lifecycle behavior?
- Which original spelling wins: CI evidence, a package-manager-native form, or the shortest form? How are ties resolved?
- How should environment assignments, working-directory changes, path prefixes, and unsupported shell syntax be compared?
- Should dedupe happen only within a config key? The same command may legitimately serve different purposes under different keys.
- Should merged suggestions retain all evidence sources, and how should that evidence be shown?
