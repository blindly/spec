---
created: 2026-12-07
id: FEAT-077
promoted_from: IDEA-004
status: accepted
title: Managed-skill version-skew protection
type: feature
---

# Managed-skill version-skew protection

## Summary

Managed skill installs must remain safe when binaries of different versions
operate on the same library and target directories. In particular, a
pre-FEAT-070 binary can remove `spec-ready` during global sync because it does
not recognize the implicitly enabled skill and treats its link or copy as
unresolved generated output.

A compatible binary records enough ownership and format information to avoid
pruning state it cannot safely interpret. It reports newer or ambiguous state
and provides actionable upgrade or repair guidance. Already-released binaries
cannot be changed by this metadata, so their limitations and a practical
mitigation are part of the feature.

## Motivation

Routine sync or update should not silently remove a skill installed by a newer
binary, overwrite newer managed content, or delete a user's local skill.
At the same time, users must still be able to detach skills and clean up
installations that the running binary can prove it owns.

Version skew can arise from multiple binaries on `PATH`, an older installation
invoked explicitly, or a downgrade. A warning understood only by newer binaries
does not protect against an older binary's existing pruning rules.

## Requirements

Addresses: REQ-016, REQ-017

- Preserve unknown, unsupported, or ambiguous managed state rather than
  automatically deleting or overwriting it.
- Continue to remove confidently identified obsolete managed installs when
  their scope and ownership are known and the operation calls for removal.
- Make compatibility, skipped cleanup, and recovery visible without requiring
  network access.
- Preserve existing repo overrides and independently installed local skills.

## Design

### Compatibility and ownership

Store versioned compatibility metadata alongside the global skill library,
outside individual skill payloads. It must identify the format version and
enough information to distinguish managed skills and their install scope and
targets from local content. Record install form and ownership evidence as
needed to distinguish links and copied directories. Metadata is an inventory,
not permission to delete a path whose current contents no longer match the
recorded managed install.

A binary that encounters a newer unsupported format, malformed metadata, or
state whose ownership it cannot establish must leave affected sources and
installs untouched, including during refresh and pruning. It reports the
affected paths and why work was skipped; it must not rewrite or downgrade
metadata it cannot interpret. Unrelated, confidently understood state may
still be synchronized. An explicit force option must not silently override
this compatibility protection.

For supported formats, prune only an install that is no longer desired in
the relevant scope and whose current identity can be verified against managed
state. Preserve changed copies, unexpected links, unknown entries, and
repo-local overrides. Keep normal `use`/`unuse` behavior for verified
installs, and report any removal that cannot safely be completed.

### Older binaries and migration

Metadata alone cannot stop a released binary that ignores it. Provide and
document a mitigation compatible with the existing older pruning rules for
`spec-ready` and future implicitly enabled managed skills. Verify it against
an actual representative pre-FEAT-070 binary or its unchanged pruning logic,
for both link and copy installs. If a particular older version or install
form cannot be protected, state that limitation explicitly and give users an
actionable alternative, such as upgrading every binary used for global sync.
Do not claim protection merely because a newer binary emits a warning.

On first sync after upgrade, adopt existing installs only when their ownership
can be established without losing user changes. Create supported metadata
without disrupting working links or copies. Preserve and report ambiguous
installs for manual inspection. Repeated sync must be safe and stable.
If an older binary has already removed an install, a compatible global sync
repairs the missing managed install when doing so does not collide with local
or unsupported state.

### Diagnostics

`spec check --global` remains read-only and reports missing or stale managed
installs, unsupported or malformed compatibility metadata, and cleanup or
repair blocked by ambiguous ownership. Guidance distinguishes upgrading the
binary from running a compatible global sync to repair a missing install, and
names affected paths. The ordinary unscoped check includes these global
findings; `spec check --repo` does not perform a global audit.

## Acceptance Criteria

- [ ] A compatible global sync records supported compatibility and ownership
      information and remains idempotent on existing recognized link and copy
      installs, without changing local skills or repo overrides.
- [ ] Tests exercise a representative pre-FEAT-070 pruning implementation
      after installation by the new binary, for link and copy forms. The
      documented mitigation prevents removal where supported; any unprotected
      case is explicitly documented with a practical user action.
- [ ] Sync and update preserve affected sources, installs, and metadata when
      the format is newer, malformed, or otherwise unsupported, and report
      the skipped paths and reason rather than silently downgrading state.
- [ ] Pruning removes a verified obsolete managed link or unchanged copy, but
      preserves and reports an unknown install, an unexpected link, and a
      locally modified copy. Force does not bypass unsupported-format safety.
- [ ] Migration adopts verifiable pre-metadata installs; ambiguous installs
      remain untouched and are reported. A compatible global sync restores a
      missing managed install without overwriting a conflicting local one.
- [ ] `spec check --global` and unscoped `spec check` report compatibility
      and repair findings with actionable guidance without changing files;
      `spec check --repo` remains scoped to the repository.
- [ ] Tests cover normal enablement and detachment, scope separation, repeated
      sync, and preservation of unrelated state alongside blocked cleanup.
