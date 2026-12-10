---
created: 2026-12-09
id: IDEA-027
status: refined
suggested_reason: This changes the durable behavior for validating and presenting agent-generated config suggestions.
suggested_type: feature
title: Stronger evidence requirements for agent config suggestions
type: idea
---

# Stronger evidence requirements for agent config suggestions

## Notes

Agent-generated config suggestions currently need only match `key: value # reason`. A vague reason like “standard Go project” can pass without identifying anything in the repository that supports the value. That makes suggestions harder to trust and audit, especially when they propose commands the user may later run.

The goal is to distinguish suggestions backed by concrete, checkable evidence from plausible guesses. Evidence might cite a repository file, manifest field, script or task name, or detected binary. A citation should support the suggested value, not merely name a path that exists. For commands assembled from several sources, the explanation should make those sources visible.

Open questions:

- Should the agent keep the line format with constrained evidence, or return structured JSON that is easier to validate?
- Which evidence can spec verify locally, and which claims still need human review? How should missing, stale, or out-of-repository paths be handled?
- Should weak suggestions be rejected, shown as advisory only, or trigger deterministic fallback? Should that happen per line or for the whole response?
- How should multiple evidence items be displayed without making suggestions hard to read, and how much support is enough for a synthesized command?
