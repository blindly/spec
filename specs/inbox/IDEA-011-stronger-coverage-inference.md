---
created: 2026-12-05
id: IDEA-011
status: refined
suggested_reason: This would change user-visible coverage inference and drift reporting in ways that can be checked against specific outcomes.
suggested_type: feature
title: Stronger coverage inference
type: idea
---

# Stronger coverage inference

## Notes

Drift detection depends on knowing which source files a spec covers. Explicit `covers:` entries are useful but easy to leave incomplete; git-history inference can suggest related files that aren't really covered. A warning without its provenance is hard to judge.

Help users find and maintain coverage, and make drift warnings show why a file is associated with a spec. `spec covers --infer` could rank candidates by evidence, while drift output could distinguish explicit coverage from inferred associations and show confidence or supporting evidence. Low-confidence changes should remain visible rather than silently disappearing.

Open questions: Would optional source anchors improve inference enough to justify annotations in code? What evidence supports each confidence tier, and how should it affect ordering or warning severity? How would existing `covers:` entries and inferred associations migrate without changing current behavior unexpectedly? Should inferred candidates require user confirmation before becoming explicit coverage?
