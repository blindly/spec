---
created: 2026-12-03
id: IDEA-003
status: refined
suggested_reason: This adds user-visible drift behavior that extends FEAT-012 and can be checked through reporting and validation.
suggested_type: feature
title: Add explicit drift opt-out for decision-only specs
type: idea
---

# Add explicit drift opt-out for decision-only specs

## Notes

`spec drift` keeps warning about specs without `covers:` entries. Some ADRs record a decision with no code to track, and some project specs are broad enough that inferring file coverage would be misleading. Repeated warnings for these cases make it easier to overlook specs that really are missing coverage.

Let authors explicitly mark a spec as having no file coverage. `spec drift` should skip the missing-coverage warning for marked specs and keep warning when `covers:` is simply omitted.

Should the marker be `drift: false` or `covers: none`? Should it be limited to ADRs or also available to broad project specs? Decide how validation should handle a marker alongside file paths, and document when to use it.
