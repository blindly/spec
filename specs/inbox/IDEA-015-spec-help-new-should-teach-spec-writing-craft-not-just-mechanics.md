---
created: 2026-12-07
id: IDEA-015
status: refined
suggested_reason: This changes discoverable user and agent guidance with outcomes that can be checked.
suggested_type: feature
title: spec help new should teach spec-writing craft, not just mechanics
type: idea
---

# spec help new should teach spec-writing craft, not just mechanics

## Notes

`spec help new` explains how to create each type, use templates, set `covers:`, and validate. It gives less help with writing a spec that is useful to reviewers and implementers. That matters because spec-ready can check structure but not substance; review quality depends on meaningful acceptance criteria, and drift detection depends on meaningful coverage.

The goal is practical guidance, with short examples, that helps people and agents:

- Separate the problem and motivation from requirements, design choices, and acceptance criteria. Show a vague criterion like “works correctly” alongside a specific, observable one.
- Choose a useful scope: one feature or several, an update to a living spec, or a task with Spec Impact. Explain that behavior-changing tasks also need the relevant living spec updated.
- Understand the typical path from draft and refinement through reading, human approval with `accept`, application, and implementation. Human judgment belongs throughout; an agent should not approve its own output.
- Connect feature `Addresses:` lines to project REQ IDs, and explain how that supports requirement coverage and traceability. Distinguish those links from file paths in `covers:`.

Open questions:

- Should the craft guidance expand `spec help new`, live in a topic guide such as `spec help writing`, or do both with a short pointer at creation time? FEAT-084’s topic guides offer room for examples, while `help new` is the natural discovery point.
- What guidance should be shared with the managed `spec` skill, and what should remain user-facing? How can overlapping guidance stay consistent without duplicating a long guide?
- How much lifecycle detail belongs here without implying every change must follow one rigid sequence?
