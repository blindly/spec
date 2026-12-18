---
covers: [internal/cmdskill/skill.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdskill/spec_test.go, internal/cmddoc/help.go, skills/spec/SKILL.md, README.md, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/skills/registry.go]
id: FEAT-044
type: feature
status: implemented
depends_on: [FEAT-026, FEAT-033]
title: local skills are first-class — global sync prunes like repo sync
verified: "2026-01-26"
---

## Summary

The enablement model is a three-tier vault: the **library**
(`~/.config/spec/skills/`) is invisible to harnesses until `use`
installs an entry into agent dirs; **repo** skills version with the
repo in `.spec/skills/`; and anything sitting in an agent dir that
spec didn't install is a **local skill** — legitimate, installed by
other means, never spec's to delete or scold.

Two gaps broke the model: the global sync path (`cmdSkillGlobal`)
never pruned un-resolved installs at all, so `unuse` couldn't hide a
skill from the harness at user level; and un-resolved dirs were
labeled "foreign" — debris to be removed — when they're local skills.

## Design

- **Prune only provable installs.** Repo pruning requires a matching
  source link or copy; a reserved name alone is not proof. User-level
  pruning uses a versioned inventory and verifies the installed link or
  copy against its record (FEAT-077).
- **Run pruning in the right scope.** Global `sync`/`update` remove
  verified installs no longer needed in the user-level resolved set or
  target set. Local and ambiguous installs are reported without removal.
  `check` stays read-only.
- **`spec skill` shows what's enabled here** — the resolved set with
  status plus a `local` group: dirs present in target dirs but not in
  the resolved set, naming where each sits (`installed by other means —
  spec doesn't manage; 'spec skill import' adopts`). The trailing
  "library (not enabled)" section leaves the main listing.
- **`spec skill library` shows the vault** — every library entry with
  its enablement (`enabled (repo)`, `enabled (global)`, or not
  enabled) and description. Works outside a repo too.
- **`use`/`unuse` flips enablement** — the only path between the vault
  and the harness's view.
- **Local ≠ problem**: an unmanaged local skill isn't a failed check.
  A collision at a desired path or an unverified recorded install is
  reported. Global `--force` never bypasses the ownership gate, and
  global `unuse` leaves enablement in place if it cannot safely detach.

## Acceptance Criteria

- [x] Global `sync`/`update` prune verified recorded links and copies
  not in the desired set, and keep changed or unverified installs.
- [x] Locals are never pruned solely because of their name; repo listings
  label independently installed dirs as local.
- [x] `use`/`unuse` is the harness-visibility gate for managed
  installs on both repo and global targets
- [x] `spec skill` shows enabled + `local` groups; `spec skill
  library` lists every vault entry with its enablement scope
- [x] No "foreign" vocabulary remains in user-facing output
- [x] Tests cover global prune (link, identical dir, differing kept)
  and the `local`/`library` listing groups

## Deferred / known edges

- Legacy global migration only adopts currently enabled installs with
  positive evidence. Untracked installs outside desired paths remain local
  and don't produce ownership findings (FEAT-083).
- `local` is reported per repo-level target only; a global-level
  local listing (`spec skill --global`) is unimplemented.
