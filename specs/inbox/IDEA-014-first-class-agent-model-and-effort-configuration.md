---
created: 2026-12-05
id: IDEA-014
status: discarded
title: first-class agent model and effort configuration
type: idea
---

# first-class agent model and effort configuration

## Notes

Named adapters currently have fixed argv. Choosing a non-default model means replacing the whole launch with `agent_cmd` or `design_agent_cmd` / `implementation_agent_cmd`, which gives up the adapter abstraction just to pass one harness flag. Users need different models for implementation and design/refinement while retaining `agent: freehand` (or another named harness), skill mappings, environment handling, and timeout inheritance.

Possible shape: add flat keys such as `agent_model`, `design_agent_model`, and `implementation_agent_model`, with optional effort keys where the adapter has a known concept. Adapter metadata would know how to inject them; for Freehand, model becomes `--model <value>` and effort becomes `--effort <value>` while preserving `freehand -p -` and stdin prompt delivery.

Open questions: whether effort belongs in the same feature or a follow-up, how model keys interact with custom commands, whether unsupported adapters fail validation or ignore the setting, how repo/global inheritance and `null` resets should work, whether model names are opaque strings or validated per harness, and how much of the effective launch `spec config` can safely display.

Discarded in favor of IDEA-015: if structured configuration is the desired end state, introducing flat model/effort keys first would create a transitional configuration surface that would soon need migration. The adapter model/effort injection design still needs to be solved under either format.
