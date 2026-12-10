---
created: 2026-12-09
id: IDEA-022
status: refined
suggested_reason: This changes the durable, user-visible behavior of applying config suggestions and can be checked against specific outcomes.
suggested_type: feature
title: Evidence-preserving config suggestion apply
type: idea
---

# Evidence-preserving config suggestion apply

## Notes

`spec config suggest` can explain its recommendations with evidence such as package scripts, CI workflow paths, or Makefile targets. Today, applying suggestions writes a generic attribution comment, so someone reading the config later can’t tell why a command was suggested without running discovery again.

Keep concise evidence beside each applied key so the config remains readable and the reason for a suggestion survives the apply. Comments should not change the config’s meaning or disturb existing user comments and values.

```yaml
# suggested by spec config suggest
# package.json scripts
build: [pnpm build]
# .github/workflows/ci.yml
verify: [pnpm test, spec validate, spec check]
```

Still to settle:

- Put evidence above each key or in a trailing comment? How should multiple sources be ordered, combined, and kept short without losing useful detail?
- Should agent-provided evidence be labeled differently from deterministic detection, and what should appear when evidence is missing?
- How should apply handle existing keys, repeated runs, and existing comments without duplicating or misattributing evidence?
- After a user edits a command list, could the old comment become misleading? Should it describe the original suggestion explicitly?
- How should evidence containing newlines or sensitive information be handled before writing it into a shared config?
