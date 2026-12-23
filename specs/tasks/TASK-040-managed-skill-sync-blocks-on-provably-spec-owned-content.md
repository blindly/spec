---
created: 2026-12-23
id: TASK-040
kind: bug
status: implemented
title: managed skill sync blocks on provably spec-owned content
type: task
---

# managed skill sync blocks on provably spec-owned content

## Problem

`spec update` (and `spec sync --global`) can refuse to refresh a managed
skill source even when its bytes are provably spec-written. The ambiguity
guard in `planManagedSkillSource` requires the recorded writer stamp to be
older than the running binary (`olderSkillStamp(prior.Stamp,
skillStamp())`). Two common cases break on that stamp check even though
`digest == prior.Digest` already proves spec owns the content:

- **Dev-build sync**: `spec sync --global` run from an unversioned
  `go build` records a stamp that can't be ordered against releases; the
  next `spec update` fails with "stale managed source with ambiguous
  ownership or payload version" for the source and every install that
  depends on it (observed after syncing the spec skill locally, then
  upgrading to v1.26.12-build-231503).
- **Downgrade**: any managed source last written by a *newer* released
  binary fails the same way when an older binary syncs — bytes match the
  recorded digest, yet the stamp ordering reads it as ambiguous.

Bytes matching the recorded digest are definitionally unmodified since
spec wrote them; ordering only matters to distinguish spec content from
user edits, which the digest already settles. The stamp clause turns a
cosmetic version-skew question into a hard failure requiring manual
repair.

## Plan

1. In `planManagedSkillSource`, split the `digest == prior.Digest` branch
   on the prior stamp rather than requiring it to order older:
   - prior stamp valid and **newer** than the running binary → keep
     blocking (FEAT-077 protects newer content), but report it as
     "newer managed skill payload from spec <stamp>; upgrade this
     binary" — the message already used elsewhere — instead of the
     misleading "ambiguous ownership".
   - prior stamp missing or unversioned (dev-build writer) → refresh:
     the digest match already proves no user edits, and converging to
     the running binary's payload is the supported state.
   - prior stamp valid and older → refresh (unchanged).
2. Keep blocking when the on-disk digest matches neither the wanted nor
   recorded payloads, keep the known-legacy digest allowance, and keep
   refusing writes from an unversioned running binary.
3. Regression tests: matching digest with unversioned prior stamp
   refreshes; matching digest with newer prior stamp blocks with the
   upgrade message; unmatched digest still blocks as ambiguous.
4. Update FEAT-077 and/or FEAT-083 wording where they describe the
   ambiguity guard.

## Spec Impact

Behavior change to the managed-skill ambiguity guard — update FEAT-077
(version-skew protection) and FEAT-083 (ownership warnings) in the same
change.

## Acceptance Criteria

- [x] A managed source whose bytes match the recorded digest with an
  unversioned or missing writer stamp refreshes instead of blocking.
- [x] The same match under a *newer* released writer stamp still blocks,
  but reports the newer-payload upgrade message rather than ambiguous
  ownership.
- [x] A source whose digest matches neither the wanted payload nor the
  recorded digest still blocks as ambiguous.
- [x] `spec update` after a dev-build sync no longer reports global skill
  failures for spec-owned sources.
- [x] FEAT-077/FEAT-083 describe the byte-provenance rule accurately.

## Outcome

`planManagedSkillSource` now proves ownership by bytes: a divergent source
whose digest equals the recorded payload refreshes regardless of the
writer's stamp (fixes dev-build and migration-stamped sources blocking
`spec update`). A recorded stamp strictly newer than the running binary
still protects the content but now reports "newer managed skill payload
from spec <stamp>; upgrade this binary" instead of ambiguous ownership.
Digests matching neither record stay ambiguous and untouched; unversioned
running binaries still cannot write managed sources. Six table cases in
`TestManagedSkillSourceOwnershipStampCases` cover every branch. FEAT-077
and FEAT-083 updated to describe the byte-provenance rule.
