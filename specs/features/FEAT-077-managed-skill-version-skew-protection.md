---
covers: [internal/cmdskill/skill.go, internal/cmdskill/skilldiff.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdskill/spec_test.go, internal/cmdskill/init.go, internal/cmdupdate/update.go, internal/cmdupdate/update_test.go, internal/cmdcheck/check.go, internal/repo/facts_test.go, internal/cmddoc/help.go, README.md, internal/cmdskill/skillownership.go, main.go, internal/cmdskill/skillownership_integration_test.go, internal/cmdskill/skillownership_test.go, internal/cmdskill/skill_legacy_test.go, internal/skills/diff.go, internal/skills/inventory.go, internal/skills/files.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/skills/registry.go]
created: 2026-12-07
id: FEAT-077
promoted_from: IDEA-004
status: implemented
title: Managed-skill version-skew protection
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# Managed-skill version-skew protection

## Summary

Managed skill installations must remain safe when different versions of `spec`
operate on the same global library and target directories. In particular, a
pre-FEAT-070 binary can remove `spec-ready` during global sync: it does not
recognize the implicitly enabled skill and can treat its link or copy as
unresolved generated output.

A compatible binary records versioned ownership and install-scope information,
uses it conservatively, and reports state it cannot safely interpret. Metadata
cannot change the behavior of already-released binaries, so this feature also
provides a tested mitigation for their pruning rules and documents any
remaining limitations.

## Motivation

Routine sync or update must not silently remove a skill installed by a newer
binary, overwrite newer managed content, or delete a user's local skill. Users
must still be able to detach skills and clean up obsolete installations when
the running binary can establish their ownership.

Version skew can arise from multiple binaries on `PATH`, an explicitly invoked
older installation, or a downgrade. A warning emitted only by newer binaries
does not protect against an older binary's existing pruning rules.

## Requirements

Addresses: REQ-016, REQ-017

- Preserve unknown, unsupported, or ambiguous managed state rather than
  automatically deleting or overwriting it.
- Remove obsolete managed installs when their scope and ownership are known,
  their current identity can be verified, and the operation calls for removal.
- Make compatibility problems, skipped work, and recovery visible offline.
- Preserve repo overrides and independently installed local skills.
- Provide a practical, verified mitigation for older binaries, and state where
  that mitigation does not protect an installation.

## Design

### Compatibility and ownership

Store versioned compatibility metadata alongside the global skill library,
outside individual skill payloads. It identifies the metadata format and
records enough information to distinguish managed skills, install scopes,
target paths, and install forms from local content. Ownership evidence must
support verification of both links and copies.

The metadata is an inventory, not unconditional permission to modify a path.
Before replacing or removing an install, verify that its current identity
matches the recorded managed install. A changed copy, unexpected link, or
unrecognized entry is not made safe to remove merely by appearing in metadata.

When metadata has a newer unsupported format, is malformed, or cannot establish
ownership, preserve the affected sources, installs, and metadata during sync,
update, refresh, and pruning. Do not rewrite or downgrade metadata the binary
cannot interpret. Report the affected paths and why work was skipped. If the
affected state cannot be isolated safely, leave the relevant managed state
untouched; unrelated state may still be synchronized when it can be
independently understood. An explicit force option must not silently override
unsupported-format protection.

For supported formats, prune only an install that is no longer desired in the
relevant scope and whose current identity can be verified. Preserve and report
unverified occupants of desired paths and recorded installs with unexpected
links or changed copies. Preserve independent harness-local skills and repo
overrides without global ownership warnings. Normal `use` and `unuse`
operations continue to install and detach verified managed skills; if a
requested removal cannot be completed safely, report it rather than implying
that it succeeded.

### Older binaries and migration

Metadata alone cannot stop a released binary that ignores it. Provide and
document a mitigation compatible with existing older pruning rules for
implicitly enabled managed skills such as `spec-ready`, `patterns`, and
`red-team`. Test the mitigation against an actual representative pre-FEAT-070 binary or its unchanged pruning
logic, for both link and copy installs created by the new binary.

Identify the older behavior and install forms covered by the test. If a
particular older version or install form cannot be protected, document that
limitation and an actionable alternative, such as upgrading every binary used
for global sync. Do not claim protection merely because a newer binary emits a
warning.

On first sync after upgrade — or the first sync that introduces a newly
reserved operational skill name — adopt pre-metadata installs only when
ownership can be established without losing user changes. Create supported metadata without
disrupting working links or copies. Leave ambiguous installs at desired paths
untouched and report their paths for manual inspection. Do not adopt or warn
about unrelated, unrecorded installs. Repeated sync must remain safe and stable.

If an older binary has already removed a managed install, a compatible global
sync restores it when the destination is missing and the source and surrounding
state are understood. It must not overwrite a conflicting local install or
unsupported state.

### Diagnostics

`spec check --global` performs a read-only audit and reports missing or stale
managed installs, unsupported or malformed compatibility metadata, and cleanup
or repair blocked by ambiguous ownership. Findings name the affected paths,
explain the condition, and distinguish upgrading the binary from running a
compatible global sync to repair a missing install. Where automatic repair is
unsafe, guidance directs the user to inspect the affected state rather than
suggesting an unconditional overwrite.

Global sync (including post-update sync) and the global audit inspect desired
paths in configured global targets and exact recorded paths, including former
targets (FEAT-083). They do not scan harness directories for unrelated local
skills. The ordinary unscoped `spec check` includes these global findings.
`spec check --repo` remains repository-scoped and does not perform a global
audit. Checks must not create, repair, or rewrite files.

### Implementation and compatibility coverage

- Format 1 lives in `skill-ownership.json` next to the `skills/` library.
  Each global destination records its name, scope and exact link text or
  copy-tree digest (including permissions and empty directories). Operational
  sources record their payload digest and the verifying binary's version stamp.
  An unreadable inventory blocks all global mutations; in a readable inventory,
  a blocked skill or install does not prevent independently verified work.
- First sync, including the per-skill migration for a newly reserved
  operational name, adopts exact source links or matching payload copies for
  active installs. It does not claim untracked obsolete paths by name. Only exact
  known payloads can establish ownership of a pre-inventory operational
  source; different unrecognized pre-inventory sources need inspection.
- Ownership of a divergent operational source is proven by bytes, not stamp
  ordering: a source whose payload digest equals the recorded digest is
  unmodified since spec wrote it, so it refreshes even when the recorded
  writer stamp is missing, unversioned (a development build), or otherwise
  cannot be ordered. Only a recorded stamp strictly newer than the running
  binary still protects the content — reported as a newer payload with an
  upgrade action, not ambiguous ownership. A digest matching neither the
  wanted nor recorded payload remains ambiguous and untouched.
- Compatible sync writes a global `skills:` entry for verified implicit
  operational skills other than `spec`, which is already known to older
  binaries. Regression tests run the unchanged prune pass from commit
  `40a954b` (before FEAT-070) against both a link and a copy installed by
  the compatible binary, including a negative control without the entry.
- This protects the active targets recognized by that older pruning pass,
  not its refresh behavior, other pruning rules, or former targets. Older
  sync can relink a copy on a system that supports links or overwrite `spec`.
  Keep the entry and target configuration when using that older binary,
  but upgrade every binary used for global sync for full protection. If an
  older sync changed the form of a recorded install, inspect the affected
  path before moving it aside and running compatible global sync.

## Acceptance Criteria

- [x] A compatible global sync records supported compatibility and ownership
      information. Repeated sync is idempotent for recognized link and copy
      installs and leaves local skills and repo overrides unchanged.
- [x] Tests run a representative pre-FEAT-070 binary or its unchanged pruning
      logic after installation by the new binary, for both link and copy forms.
      They verify the documented mitigation where supported; documentation
      identifies the tested coverage and gives a practical action for any
      unprotected case.
- [x] Sync and update preserve affected sources, installs, and metadata when
      the format is newer, malformed, or otherwise unsupported. They report
      skipped paths and reasons without silently downgrading state. Independently
      understood unrelated state can still be synchronized.
- [x] Pruning removes a verified obsolete managed link or unchanged copy in
      the relevant scope, including former targets. It preserves and reports
      unverified desired-path occupants, unexpected recorded links, and
      locally modified recorded copies. Unrelated local installs are left
      untouched without findings. Force does not bypass unsupported-format
      protection.
- [x] Migration adopts verifiable pre-metadata installs without disrupting
      them; ambiguous installs at desired paths remain untouched and are
      reported. A compatible global sync restores a missing managed install
      without overwriting a conflicting local install or unsupported state.
- [x] `spec check --global` and unscoped `spec check` report compatibility,
      cleanup, and repair findings with affected paths and actionable guidance,
      without changing files. `spec check --repo` does not audit global state.
- [x] Tests cover normal enablement and detachment, scope separation, repeated
      sync, and preservation of unrelated state alongside blocked cleanup.
