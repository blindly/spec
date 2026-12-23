---
covers: [internal/cmdskill/skillownership.go, main.go, internal/cmdskill/skillownership_integration_test.go, internal/cmdskill/skillownership_test.go, internal/cmdskill/skill_legacy_test.go, internal/cmdskill/skill.go, internal/cmdupdate/update.go, internal/cmdupdate/update_test.go, internal/cmdcheck/check.go, internal/repo/facts_test.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, internal/skills/inventory.go, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/skills/registry.go]
created: 2026-12-07
id: FEAT-083
status: implemented
title: Actionable global skill ownership warnings
type: feature
verified: 5e92335627e517fe51684ff4dd0eac41589142e3
---

# Actionable global skill ownership warnings

## Summary

Global skill ownership auditing should warn only about state that affects a
managed skill path or a verified managed install. Independent user-local
skill directories must be preserved without producing repeated warnings
merely because they exist in a known agent skill directory. Scanning for
obsolete managed state should use the ownership inventory and desired
managed paths rather than treating every directory in every known harness
location as spec-related.

## Motivation

The version-skew protection introduced by FEAT-077 is intentionally
conservative, but its current audit scan conflates two different questions:

- Where should spec install or repair desired global skills?
- Which paths might contain obsolete managed installs that spec has evidence
  it owns?

To answer the second question, the implementation scans every known agent
skill directory, even inactive ones absent from `skill_agents` or
`skill_global_targets`. A manual user skill such as
`~/.claude/skills/guidelines` therefore produces a persistent warning even
when Claude is not a configured target. A manually installed, globally
unenabled copy in an active target produces a similar warning. Because there
is no ownership evidence to act on and no acknowledgment mechanism, the
warning can never be resolved within spec.

This makes routine `spec update` output noisy and trains users to ignore
warnings that should indicate real conflicts. It also exceeds spec's proper
scope: spec manages the paths of enabled and operational skills, not the
whole namespace of every harness skill directory.

## Requirements

Addresses: REQ-026

- Active global target configuration continues to control where desired
  skills are installed; repo overrides do not affect global scope.
- The ownership inventory remains the authoritative evidence for pruning or
  repairing obsolete managed installs, including installs in target dirs
  that are no longer active.
- Unrecorded installs for skills that are not desired at global scope are
  independent local state. They must be left untouched and must not produce
  repeated sync, update, or check warnings merely for existing.
- An unrecorded install that collides with a desired managed or enabled
  skill remains a blocking finding when ownership cannot be established
  through inventory or permitted migration evidence.
- Recorded installs whose current identity no longer matches the inventory
  remain findings whether their target directory is active or inactive.
- Migration may adopt exact desired legacy installs when their link or
  payload identity proves ownership. This includes first-run migration and
  newly managed operational skills absent from an existing inventory's
  source proofs; it must not claim divergent or unrelated user content.

## Design

### Audit scope

Separate the audit inputs into three categories:

1. **Desired managed paths** — paths for managed operational skills and
   globally enabled library skills inside active global target directories.
2. **Recorded managed paths** — exact install paths present in
   `skill-ownership.json`, regardless of whether their parent directory is
   still an active target.
3. **Local paths** — anything else in a harness skill directory.

Global sync and check need inspect only the first two categories. They do
not enumerate unrelated entries in known harness directories. In particular,
`~/.claude/skills` is not scanned at all when Claude is not an active
configured target, and an active target is scanned only for desired or
recorded skill paths rather than every skill-like entry it contains.

This does not weaken cleanup. Verified obsolete installs are still known
through the inventory and can be removed after identity verification.
Unrecorded pre-inventory installs could never be removed safely anyway; if
one later collides with a desired skill, it is reported at the point it
becomes relevant.

### Finding classification

Classify findings by whether they affect managed work:

- **Blocking/ambiguous managed state:** a desired managed path already
  exists but ownership cannot be verified; a recorded install changed; a
  recorded operational source is stale or ambiguous (a divergent source is
  ambiguous only when its digest matches neither the wanted nor the
  recorded payload — bytes matching the record prove spec ownership and
  refresh, while a strictly newer recorded stamp reports as a newer
  payload with an upgrade action); inventory metadata is malformed or
  unsupported. These remain warnings or failures according to
  the existing severity rules.
- **Independent local state:** an unrecorded install for a skill that is not
  globally desired. Preserve it silently in routine sync/update output. An
  explicit inventory or skill listing may describe it as local where that
  output already exists, but it is not an ownership warning.
- **Missing or stale desired state:** a desired managed install or source is
  missing, stale, or inconsistent. Continue reporting and repairing it under
  the existing ownership rules.

No acknowledgment database is introduced. The need for acknowledgment
disappears once independent local state is not treated as a finding.

### Migration behavior

Migration inspects desired paths so exact links or payload copies can be
adopted without changing their form. This applies both to a first migration
from a pre-inventory installation and to newly managed operational skills
whose source proof is absent from an existing inventory. Divergent copies
are not adopted. If a divergent copy occupies a desired path, migration
reports that concrete conflict. Divergent copies for undesired skills are
local state and do not warn.

Update FEAT-077's living documentation in the same implementation so its
reporting contract matches this narrower, actionable audit model. Document
that spec does not manage or audit unrelated harness-local skills unless
they collide with a desired or recorded managed path.

## Acceptance Criteria

- [x] A physical user-local skill in an inactive known harness directory,
      such as `~/.claude/skills/guidelines` when Claude is not configured,
      produces no warning during global sync, update, or check and is left
      untouched.
- [x] An unrecorded physical copy of a library skill that is not globally
      enabled produces no ownership warning merely because it exists in an
      active global target.
- [x] If that same skill is later enabled globally, the unrecorded copy is
      reported as a conflicting install and is not overwritten.
- [x] Recorded obsolete installs in inactive former target directories are
      still inspected and removed only when their current identity matches
      the inventory.
- [x] Recorded installs or sources with changed, unexpected, or ambiguous
      identity still produce ownership findings regardless of target
      activity.
- [x] Migration adopts exact desired legacy links/copies without changing
      their form, including newly managed operational skills absent from
      existing source proofs, and never adopts divergent user content.
- [x] Repeated `spec update` or `spec sync --global` output is quiet for
      independent local skills while preserving actionable findings.
- [x] Tests cover active/inactive target separation, undesired local copies,
      desired-path collisions, recorded former-target cleanup, migration,
      and update output.
- [x] Help, README, the spec skill, and FEAT-077 accurately describe the
      actionable ownership audit contract.
