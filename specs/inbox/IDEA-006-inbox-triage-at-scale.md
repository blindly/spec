---
created: 2026-12-05
id: IDEA-006
status: refined
suggested_reason: This adds a checkable inbox review and triage workflow to the existing idea lifecycle.
suggested_type: feature
title: Inbox triage at scale
type: idea
---

# Inbox triage at scale

## Notes

Batch refinement makes it easier to prepare ideas, but a large inbox still takes too much one-by-one work to review and turn into typed specs. The goal is a quick, deliberate pass through refined ideas: see enough context to decide, then promote, discard, defer, or merge without losing track of what happened.

An interactive `spec inbox triage` flow could offer those choices in the CLI, with batch promotion for clearly selected ideas and an explicit confirmation before changes. Simple title/body similarity could flag possible overlaps for review, rather than automatically treating them as duplicates.

Open questions: Should this start in the CLI or web UI? What should a batch confirmation show, and how reversible are promotion and discard? Does deferring change an idea’s status or just leave it for later? When merging, should notes be combined, or should duplicates be closed with cross-references?
