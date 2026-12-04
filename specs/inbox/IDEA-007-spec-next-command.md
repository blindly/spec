---
created: 2026-12-04
id: IDEA-007
status: new
title: spec next command
type: idea
---

# spec next command

## Notes

Add a `spec next` command that inspects the repository's current spec state
and recommends the next thing to tackle.

Possible inputs to the recommendation:

- accepted or proposed project/feature/task work, especially dependency-ready
  items shown by `spec roadmap`
- drift warnings for living specs
- due reminders and other recurring obligations
- inbox ideas that need refinement or promotion
- specs with unresolved template placeholders
- failing validation, check, or verification state

Open questions:

- Should it print one best next action or a ranked short list?
- Should it be purely advisory, or support acting on the recommendation (for
  example `spec next --apply` or printing the exact `spec apply` command)?
- How should maintenance work such as drift/reminders rank against approved
  implementation work?
- Should the output explain why the item is next and what evidence was used?
- Should agent configuration influence the recommendation, or should this be
  deterministic and read-only?
