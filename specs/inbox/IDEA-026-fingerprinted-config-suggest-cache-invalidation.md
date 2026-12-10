---
created: 2026-12-09
id: IDEA-026
status: new
title: Fingerprinted config suggest cache invalidation
type: idea
---

# Fingerprinted config suggest cache invalidation

## Notes

`.spec/suggest.cache` currently lets `--apply` reuse a scan for 30
minutes. That avoids a second expensive agent run, but a repo can change
within the TTL: package scripts, workflows, Makefiles, lockfiles, or even
the configured agent can make the cached suggestions stale.

Possible shape: store a fingerprint of the inputs used to produce the
scan alongside the cached suggestions. Relevant inputs could include CI
files, manifests, lockfiles, task files, hosting configs, `.spec/` state,
and the effective agent configuration. `--apply` recomputes the
fingerprint and refuses or rescans on mismatch; TTL remains a fallback.

Questions to settle:

- Should the fingerprint hash file contents, mtimes, or a manifest of
  relevant paths?
- How are deleted and newly added evidence files detected cheaply?
- Can the cache format gain a metadata header without breaking older
  caches?
- Should agent/model configuration changes invalidate the scan?
