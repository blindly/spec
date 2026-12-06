---
created: 2026-12-05
id: IDEA-011
status: new
title: Stronger coverage inference
type: idea
---

# Stronger coverage inference

## Notes

Coverage drives drift detection, but inference from git history can be noisy and explicit `covers:` maintenance is easy to forget. Better provenance would help users judge whether a drift warning is meaningful.

Explore optional source anchors, confidence tiers, or metadata that distinguishes explicit coverage from inferred coverage. `spec covers --infer` could rank candidate files by evidence, while drift output could separate high-confidence explicit coverage from low-confidence inferred coverage.

Open questions: whether source annotations are too invasive, how metadata migrates existing specs, how confidence affects drift ordering, and whether low-confidence changes should warn differently rather than disappearing.

