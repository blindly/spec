---
created: 2026-12-09
id: IDEA-022
status: new
title: Evidence-preserving config suggestion apply
type: idea
---

# Evidence-preserving config suggestion apply

## Notes

Suggestions carry useful evidence (`package.json scripts`, a workflow
path, a Makefile target), but `--apply` currently writes only a generic
`# suggested by spec config suggest` block. Once applied, the reason for
each command is lost.

Possible shape: write evidence as comments adjacent to the applied keys:

```yaml
# suggested by spec config suggest
# package.json scripts
build: [pnpm build]
# .github/workflows/ci.yml
verify: [pnpm test, spec validate, spec check]
```

Multiple evidence sources could be combined or listed as separate comment
lines. The writer should keep comments short enough that config remains
readable.

Questions to settle:

- Should evidence be a comment above the key or a trailing ` # …` comment?
- How should several evidence sources for one key be wrapped or ordered?
- Should agent-provided evidence be marked differently from deterministic
  detection?
- Can the applied comments stay useful after users later edit the list?
