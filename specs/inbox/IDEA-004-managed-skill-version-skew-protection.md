---
created: 2026-12-05
id: IDEA-004
status: refined
suggested_reason: This changes durable skill-management behavior and has observable protection and diagnostic outcomes.
suggested_type: feature
title: Managed-skill version-skew protection
type: idea
---

# Managed-skill version-skew protection

## Notes

Managed operational skills need install metadata that survives version skew. A pre-FEAT-070 binary running global sync removed `spec-ready` because it treated a link or copy it didn't recognize as unresolved generated output. A routine sync with an older binary shouldn't silently delete a skill installed by a newer one.

Explore a library manifest or format version alongside conservative pruning: only remove managed state the running binary can confidently identify as safe to remove. Unknown or newer state should be preserved and reported. A newer-format warning could also explain why cleanup was skipped.

Questions to resolve: where should compatibility metadata live, and what does it need to identify? How can already-released older binaries be protected, given that they won't understand new metadata? How should existing installs migrate, and what should `spec check` say about upgrading or repairing an affected install?
