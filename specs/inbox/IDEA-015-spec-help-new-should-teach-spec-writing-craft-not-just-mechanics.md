---
created: 2026-12-07
id: IDEA-015
status: new
title: spec help new should teach spec-writing craft, not just mechanics
type: idea
---

# spec help new should teach spec-writing craft, not just mechanics

## Notes

`spec help new` already covers creation mechanics well: type selection with
examples, template overrides, covers:/spec-ready guidance, validate. What it
does not teach is the craft of writing a good spec — and craft is what
downstream features depend on: spec review quality is bounded by acceptance
criteria quality, the spec-ready gate can only check structure not
substance, and drift accuracy depends on meaningful covers.

The gap, roughly:

- What belongs in each section — Summary vs Motivation vs Requirements vs
  Design vs Acceptance Criteria — and what a good acceptance criterion
  looks like (checkable, grounded, specific) versus a vague one ("works
  correctly").
- Feature granularity: when a change is one feature versus several, when
  to update a living spec instead of creating a new one, when a task with
  Spec Impact is the right vehicle instead.
- The lifecycle end-to-end: draft → refine → read → accept → apply →
  implemented, and where human judgment belongs (accept is approval, not
  something the agent does to its own output).
- How requirements trace: feature Addresses: lines cite project REQ ids,
  and why that matters.

Open questions:

- Is this an expansion of the `spec help new` command doc, a new topic
  guide (`spec help writing` / `spec help specs`), or both with a pointer?
  Topic guides (FEAT-084) exist for exactly this kind of subsystem
  concept documentation — but discoverability favors putting it where
  users look when creating.
- How much belongs in the CLI versus in the managed `spec` skill that
  agents consume? Users and agents need overlapping but not identical
  guidance.
