---
created: 2026-12-09
depends_on: [FEAT-088]
id: IDEA-017
status: new
title: spec config suggest clean integration
type: idea
---

# spec config suggest clean integration

## Notes

V2 follow-up to FEAT-088. FEAT-088 is a hard prerequisite: the `clean:`
configuration key and `spec clean` execution semantics must exist before
`spec config suggest` can propose them.

Possible shape: extend `spec config suggest` with evidence-backed cleanup
suggestions only — for example, an existing package.json `clean` script or
Makefile `clean` target. The important boundary is that spec may surface a
cleanup entrypoint the repository already declares, but must not invent
destructive cleanup commands or infer deletion targets such as
`node_modules`/`__pycache__` merely from the detected stack.

Questions to settle:

- Should suggestions remain deterministic-only, or may a configured agent
  propose `clean:` when it finds explicit cleanup scripts or documentation?
- If agents participate, what evidence must they cite, and how do we make
  invented `rm -rf` commands unacceptable?
- Should `--apply` treat `clean:` differently because the commands are
  destructive, or is review-before-apply sufficient?
- Should README/help warning text be part of applied suggestions?
- Does REQ-020 need to name `clean` explicitly once this lands?
