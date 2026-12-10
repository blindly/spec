---
created: 2026-12-09
id: IDEA-026
status: refined
suggested_reason: This changes the user-visible conditions under which cached config suggestions may be reused and applied.
suggested_type: feature
title: Fingerprinted config suggest cache invalidation
type: idea
---

# Fingerprinted config suggest cache invalidation

## Notes

`.spec/suggest.cache` lets `spec config suggest --apply` reuse a scan for 30 minutes, avoiding a second expensive agent run. But the repository can change during that window: edits to scripts, workflows, Makefiles, lockfiles, or agent configuration can make the suggestions stale.

The goal is to reuse a scan only when it is still fresh *and* its relevant inputs match. Store a fingerprint alongside the suggestions, then recompute it before applying. It should cover additions and deletions as well as edits, without making the check as expensive as another agent scan. The TTL remains an upper limit, not proof that the scan is current.

Questions to settle:

- Which repository files and `.spec/` state actually inform the scan? Should fingerprints use contents, metadata, or a combination, and how should path discovery detect new and deleted evidence?
- Should changes to the effective agent command, model, or other configuration invalidate the cache? Avoid storing secrets in cache metadata.
- On a mismatch, should `--apply` rescan automatically or stop and ask the user to run a new scan?
- How should old, malformed, or unreadable caches be handled? A versioned format could treat caches without a fingerprint as misses rather than trusting them.
- How should changes during a scan or between validation and apply be handled?
