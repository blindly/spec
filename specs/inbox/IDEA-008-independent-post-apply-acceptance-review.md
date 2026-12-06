---
created: 2026-12-05
id: IDEA-008
status: new
title: Independent post-apply acceptance review
type: idea
---

# Independent post-apply acceptance review

## Notes

`spec apply` can report implementation status accurately, but nothing independently checks whether the resulting diff satisfies the target spec's acceptance criteria. An agent can mark a spec implemented while missing part of the requested behavior.

Add an optional reviewer pass after implementation that compares the diff, spec, and verification output and returns a structured verdict: satisfied, unverifiable, or failed. This is different from the existing post-apply drift review, which asks whether other living specs became stale.

Open questions: opt-in versus default, blocking versus advisory failures, which agent class reviews, whether this belongs in core or a `post_apply_skills` hook system, and how evidence should be recorded.

