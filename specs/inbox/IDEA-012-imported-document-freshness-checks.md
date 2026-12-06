---
created: 2026-12-05
id: IDEA-012
status: new
title: Imported-document freshness checks
type: idea
---

# Imported-document freshness checks

## Notes

Imported documents record their source, but the tool does not distinguish an intentional frozen snapshot from a copy that may now be stale. This matters when reference documents are copied between related repositories.

Store enough source metadata to detect that the source changed, then surface freshness in `spec check` or a dedicated command. Provide an explicit frozen/snapshot marker for imports that should never warn, and possibly an update flow that re-imports while preserving the local spec id.

Open questions: hash versus mtime, missing or moved sources, relative path resolution, whether remote sources are ever allowed, and how updating should handle local edits made after import.

