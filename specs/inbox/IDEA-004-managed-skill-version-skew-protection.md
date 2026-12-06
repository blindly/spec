---
created: 2026-12-05
id: IDEA-004
status: new
title: Managed-skill version-skew protection
type: idea
---

# Managed-skill version-skew protection

## Notes

Managed operational skills need forward-compatible install metadata. An older binary can currently treat links or copies it does not know as unresolved generated output and prune a newer managed skill; this happened when a pre-FEAT-070 binary ran global sync and removed `spec-ready`.

Explore a library manifest or format version plus conservative pruning rules: unknown managed state should be left alone or reported, never removed merely because the running binary predates it. Consider warning when the library was written by a newer spec format.

Open questions: where the manifest belongs, how older binaries degrade, what compatibility metadata is enough, and how `spec check` should explain the repair path.

