---
created: 2026-12-09
id: IDEA-027
status: new
title: Stronger evidence requirements for agent config suggestions
type: idea
---

# Stronger evidence requirements for agent config suggestions

## Notes

Agent suggestions currently only need to fit the `key: value # reason`
output shape. A vague reason such as “standard Go project” is accepted
even when it names no concrete evidence. Stronger evidence requirements
would make agent suggestions more trustworthy and easier to audit.

Possible shape: require each agent suggestion to cite a file, manifest
field, script name, task name, or detected binary that spec can verify.
The parser could reject missing evidence, validate cited paths, or mark
weakly evidenced lines as advisory instead of applyable. A structured
output format may be easier to validate than free-form text.

Questions to settle:

- Is `key: value # evidence` enough if the evidence must contain a real
  path or token, or should the agent emit JSON?
- Which evidence should be machine-verifiable versus merely human-readable?
- Should weak agent output fall back to deterministic detection as a whole,
  or only drop the weak lines?
- How should evidence be shown for commands synthesized from multiple
  files?
