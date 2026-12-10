---
created: 2026-12-09
id: IDEA-019
status: refined
suggested_reason: This changes the durable behavior of CI discovery and the lifecycle command suggestions it produces.
suggested_type: feature
title: Shell-correct CI command extraction
type: idea
---

# Shell-correct CI command extraction

## Notes

CI discovery can suggest workflow `run:` lines as lifecycle commands, but spec executes those commands as argv, not as shell scripts. For example, `npm ci && npm test` would pass `&&` and the remaining words as literal arguments. Multiline blocks, environment assignments, and step or job `working-directory` settings can also change what a command means.

Make suggestions preserve the relevant workflow behavior when run locally. Plain commands should remain simple argv where possible; compound scripts may need explicit shell wrapping, while steps that cannot be represented safely should be skipped or surfaced with a warning rather than applied. Avoid silently dropping setup commands or suggesting CI-only expressions, secrets, or shell features that cannot work locally.

Questions to settle:

- When is wrapping the whole script preferable to extracting only the relevant lifecycle command, given that setup steps may have side effects?
- How should working directories and environment settings be represented, including inherited job defaults and step overrides?
- Which shell syntax, shell choices, GitHub Actions expressions, and multiline constructs can be supported faithfully, and which should trigger a warning or skip?
- Should workflows be parsed structurally rather than matching `run:` lines, and how does that fit the stdlib-only constraint?
- How should users see skipped or uncertain suggestions before anything is applied?
