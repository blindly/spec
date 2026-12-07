---
created: 2026-12-05
id: IDEA-010
status: refined
suggested_reason: This adds durable, checkable CLI behavior for machine-readable access to repository state.
suggested_type: feature
title: Machine-readable command output
type: idea
---

# Machine-readable command output

## Notes

Agents and shell scripts need everyday repository state without scraping aligned tables, which can change or be awkward to parse. Human-readable output should remain the default.

Add an opt-in `--json` form to high-value read-only commands such as `status`, `inbox`, `ls`, `drift`, and `roadmap`. The output should expose useful state with documented, stable schemas so automation can rely on it. Consider `validate` and `check` later.

Open questions: Should schemas share a version or be versioned per command, and what changes count as breaking? How should warnings, errors, exit codes, and empty results work? Should paths be repo-relative or absolute? How should filters and existing flags affect JSON output? Where does this overlap with `spec export`, which provides full metadata?
