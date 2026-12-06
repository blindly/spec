---
created: 2026-12-05
id: IDEA-010
status: new
title: Machine-readable command output
type: idea
---

# Machine-readable command output

## Notes

Only some commands have machine-oriented output today. Agents and shell automation would benefit from stable JSON forms of everyday state without parsing aligned tables.

Add `--json` to high-value read-only commands such as `status`, `inbox`, `ls`, `drift`, and `roadmap`; possibly `validate` and `check` later. Schemas should be explicit and versioned enough that automation can rely on them while human output remains the default.

Open questions: schema versioning, error and warning representation, whether ids/paths are absolute or repo-relative, and how this relates to the existing full metadata `spec export`.

