---
created: 2026-12-05
id: IDEA-004
status: new
title: Batch first-pass refinement for inbox ideas
type: idea
---

# Batch first-pass refinement for inbox ideas

## Notes

Something like `spec inbox refine`: a batch first pass over new (unrefined) ideas in the inbox, running the standard refinement on each. Motivation: a backlog of raw ideas is invisible to advise (only refined ideas surface), and refining 15 ideas one command at a time is orchestration tedium. The first-pass refine is a small bounded prompt, and its output is itself the best triage aid — a refined idea exposes whether there is a real design there, far easier to judge than raw notes. The human gate stays at review/promote/accept, so the batch commits the user to nothing.

Design questions: serial or parallel agent runs; whether one failing refinement aborts the batch or is reported and skipped; skip semantics for already-refined ideas (skip by default, `--force` to re-refine?); how progress and failures are reported at the end. Interacts with FEAT-068: batch refinement uses the design class, so users control cost and quality in one place.
