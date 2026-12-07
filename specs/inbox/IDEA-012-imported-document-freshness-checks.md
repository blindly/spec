---
created: 2026-12-05
id: IDEA-012
status: refined
suggested_reason: This adds durable, user-visible behavior for tracking and reporting imported-document freshness.
suggested_type: feature
title: Imported-document freshness checks
type: idea
---

# Imported-document freshness checks

## Notes

Imported documents record their source, but don’t say whether the copy is an intentional snapshot or should stay in sync. A reference copied from a related repository can therefore drift without anyone noticing.

Make it possible to record enough source metadata at import time to report whether a tracked source has changed. Surface the result in `spec check` or a dedicated command, and let users explicitly mark an import as frozen so it won’t warn. An update flow could re-import a changed source while preserving the local spec ID.

Open questions: Should freshness use a content hash rather than mtime? How should existing imports without enough metadata be handled? How are relative paths resolved, and what should happen when a source is missing or moved? Should remote sources be supported at all, given the offline-first approach? If updates are supported, how should they detect and protect local edits?
