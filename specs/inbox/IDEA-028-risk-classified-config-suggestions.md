---
created: 2026-12-09
id: IDEA-028
status: refined
suggested_reason: This changes user-visible suggestion and apply behavior with outcomes that can be checked.
suggested_type: feature
title: Risk-classified config suggestions
type: idea
---

# Risk-classified config suggestions

## Notes

`spec config suggest` presents lifecycle commands alike even though their likely effects differ: `pre_commit` and `verify` are usually checks, `build` typically writes local artifacts, `deploy` may affect external systems, and `clean` may delete files. These are expectations, not guarantees: even a check command can have side effects.

Make the likely risk visible when suggestions are shown, and consider stronger opt-in before writing higher-risk suggestions to configuration. Applying a suggestion configures a command; it does not itself make that command safe to run. IDEA-017 is the first concrete consumer for destructive cleanup suggestions.

Questions to settle:

- Are classes fixed by key, inferred from command text, or a combination? How should unknown or misleading commands be handled without implying a safety guarantee?
- Should bulk apply exclude risky suggestions unless explicitly selected, such as with `--apply=<key>`, or require confirmation? What happens in non-interactive use?
- How can output briefly explain the reason for a classification, and where should that explanation live: suggestion metadata, config documentation, or both?
- How should this interact with existing apply behavior and already-configured commands?
