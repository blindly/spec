---
covers: [internal/cmddoc/help.go, internal/cmddoc/help_topics.go, help_writing_test.go, README.md, skills/spec/SKILL.md, specs/project/PROJ-001-spec.md]
created: 2026-12-11
id: FEAT-105
promoted_from: IDEA-015
status: implemented
title: spec help new teaches spec-writing craft
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec help new teaches spec-writing craft

## Summary

`spec help new` explained how to create each spec type, use templates, set
`covers:`, and validate — the mechanics — but said little about writing a spec
that is useful to a reviewer or implementer. It now includes concise
writing-craft guidance (problem/requirements/design/acceptance separation,
verifiable criteria, scope choice, `Addresses:` vs `covers:`) and points to a
new `spec help writing` topic guide with examples and the
draft→accepted→implemented lifecycle.

## Motivation

Structure checks (validate, spec-ready) prove headings exist but not that a
spec is worth building. Review quality depends on meaningful acceptance
criteria, drift detection depends on honest `covers:`, and traceability
depends on correct `Addresses:` links — none of which structure can enforce.
New users and agents hit `spec help new` first, so it is the right place for a
short dose of craft, with a topic guide for depth. Keeping the topic separate
avoids bloating the per-command usage block while still being discoverable
from it.

## Requirements

Addresses: REQ-033

## Design

### Placement

- `spec help new` gains a compact "Writing craft" section: problem-first
  motivation, requirements vs design vs acceptance, a vague-vs-specific
  acceptance criterion example (`works correctly` vs an observable behavior),
  scope choice (feature/split/task-with-Spec-Impact), and the `Addresses:` vs
  `covers:` distinction. It ends with `See spec help writing`.
- `spec help writing` is a new topic guide (in `help_topics.go`, the existing
  topic registry, so it cannot shadow a command) covering the four questions,
  verifiable criteria with examples, scope, `Addresses:` vs `covers:`, and the
  draft→proposed→accepted→implemented lifecycle with the human-approval
  boundary.
- The usage footer advertises `spec help writing`; README and the managed
  `spec` skill point to it.

### Consistency

The `new` block stays short and defers depth to the topic, so the two do not
duplicate a long guide. The skill references `spec help writing` rather than
restating it, matching how the skill already defers subsystem detail to topic
guides.

### Non-goals

No behavioral change to creation, validation, or the lifecycle gates; this is
documentation surfaced through the existing help/topic mechanism. No new flags.

## Acceptance Criteria

- [x] `spec help new` includes writing-craft guidance and a pointer to
      `spec help writing`.
- [x] `spec help writing` exists as a topic (not a command), covers the four
      questions, verifiable criteria, scope, `Addresses:`/`covers:`, and the
      lifecycle, and is advertised in the usage footer.
- [x] README and the managed `spec` skill point to the new guide without
      duplicating it.
