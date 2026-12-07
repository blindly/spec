---
created: 2026-12-05
id: IDEA-008
status: refined
suggested_reason: This adds a user-visible review capability with behavior and outcomes that can be checked.
suggested_type: feature
title: Independent post-apply acceptance review
type: idea
---

# Independent post-apply acceptance review

## Notes

`spec apply` can report what happened during implementation, but that doesn't independently establish that the result meets the target spec's acceptance criteria. An agent may mark a spec implemented while missing requested behavior or relying on incomplete verification.

Add an optional review pass that compares the target spec and acceptance criteria with the implementation diff and verification output. It should return a structured verdict—satisfied, unverifiable, or failed—with enough evidence to explain the result and any gaps. This is separate from post-apply drift review, which checks whether other living specs have become stale.

Questions to settle: Should review be opt-in or default, and should failed or unverifiable verdicts block an implementation status change or be advisory? What makes the reviewer independent, and which agent or role should perform it? What diff and verification evidence should it receive, especially when changes predate the apply? Should this live in core or a `post_apply_skills` hook system, and where should verdicts and evidence be recorded?
