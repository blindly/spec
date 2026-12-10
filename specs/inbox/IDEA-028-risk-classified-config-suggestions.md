---
created: 2026-12-09
id: IDEA-028
status: new
title: Risk-classified config suggestions
type: idea
---

# Risk-classified config suggestions

## Notes

Lifecycle commands do not all carry the same risk. `pre_commit` and
`verify` are normally read-only checks, `build` writes local artifacts,
`deploy` can affect external systems, and the planned `clean` key can be
destructive. `spec config suggest` currently presents all keys alike.

Possible shape: classify suggested keys by risk and reflect that in
output and apply behavior. Safe checks could apply normally; local
artifact commands could be marked as writing files; deploy and clean
suggestions could require explicit selection or additional confirmation.
IDEA-017 is the first concrete consumer for destructive cleanup
suggestions.

Questions to settle:

- Are risk classes fixed by key, inferred from command text, or both?
- Should risky suggestions require `--apply=<key>` rather than a second
  confirmation prompt?
- How should output explain why a key is risky without becoming noisy?
- Does this belong in suggestion metadata, config documentation, or both?
