---
covers: [internal/cmdskill/skill.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdskill/spec_integration_test.go, internal/cmdskill/spec_test.go, internal/cmdskill/init.go, internal/cmdupdate/update.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/skills/registry.go]
created: 2026-12-02
depends_on: [FEAT-025, FEAT-026, FEAT-030, FEAT-045]
id: FEAT-052
status: implemented
title: global managed spec skill
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# global managed spec skill

## Summary

The agent-facing `spec` skill has one physical, managed source copy in
the global skill library at `~/.config/spec/skills/spec`. It is implicitly
enabled at user level and installed only into user-level agent skill dirs;
repo sync no longer materializes a copy into every spec-managed repo.

## Motivation

The `spec` workflow is global operational guidance, not repo-owned content.
Copying it into `.devin/skills/`, `.agents/skills/`, and `.claude/skills/`
in every repository multiplies stale copies, migration work, and commit
friction. A single managed library copy gives one authoritative on-disk
source while harnesses continue to consume it through their user-level
skill dirs.

## Requirements

Addresses: REQ-016, REQ-017

## Design

- **Physical managed source.** The operational source is the physical
  library directory `~/.config/spec/skills/spec`. The embedded skill
  payload remains in the binary as the bootstrap and update payload:
  global sync writes or replaces the library copy with the embedded
  content when the current source can be verified and is not newer.
  Unknown versions and direct edits are reported and preserved (FEAT-077).
- **Global scope.** `spec` is implicitly enabled at user level. It does
  not appear in `skills:` and cannot be disabled through `use`/`unuse`.
  Global sync installs it into the user-level agent skill dirs, normally
  as symlinks to the library copy. Repo sync does not install the global
  copy into repo targets. Harnesses merge user-level and repo-level
  skill dirs, so the skill remains visible inside every repo.
- **Explicit repo override.** A repo may still deliberately fork the
  workflow with `spec skill adopt spec`, creating `.spec/skills/spec`.
  That repo-owned fork is the only repo-scope exception and follows the
  normal repo skill rules. Removing it reverts to the global copy.
- **Resolution.** For the name `spec`, resolution is: repo fork
  `.spec/skills/spec` → physical library `~/.config/spec/skills/spec` →
  embedded fallback. The fallback exists so a fresh binary can bootstrap
  and so inspection remains meaningful before the first global sync.
- **Migration.** When no `.spec/skills/spec` fork exists, repo sync
  removes obsolete `spec` installs from repo agent-skill targets only
  when ownership can be established. A reserved name alone is not proof;
  byte-different legacy copies are left for inspection (FEAT-077).
- **Update propagation.** `spec update` already re-runs global sync
  through the new binary; that path now refreshes the managed library
  copy first and then refreshes user-level installs. Manual binary
  replacement requires `spec sync --global` for the same effect
  (`spec skill sync --global` remains the compatibility spelling).
- **Windows/link fallback.** Symlinks are the normal install form. Where
  linking fails, the existing copy fallback remains; those copies are
  derived install output, while the library copy remains the single
  source.

## Acceptance Criteria

- [x] Global sync seeds a missing `~/.config/spec/skills/spec` and
  refreshes verified older sources without requiring `--force`, while
  preserving unverified changes
- [x] `spec` resolves as a library skill once seeded; `spec skill
  which spec` names the physical library path
- [x] Repo sync does not install the default global `spec` skill into
  repo agent-skill targets
- [x] Repo sync removes obsolete generated `spec` installs from repo
  targets when no `.spec/skills/spec` fork exists, including copies
  written by older binaries
- [x] `.spec/skills/spec` remains an explicit repo override and installs
  like any other repo-owned skill
- [x] Repo `spec skill`/`spec check` report the global `spec` skill
  against user-level target dirs, not missing repo-local installs
- [x] `spec skill library` lists `spec` once as globally enabled
- [x] The embedded fallback still allows bootstrap before the library is
  seeded
- [x] Tests cover seeding, update overwrite, repo migration/pruning,
  repo override, global install linking, and fallback resolution
