---
covers: [internal/cmdskill/skill.go, internal/cmddoc/help.go, internal/cmdskill/spec_test.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go]
created: 2026-11-18
id: FEAT-030
status: implemented
title: Linked skill installs
type: feature
verified: 1751242ee09496a41c39f0b3615b1b669685dcc7
---

# Linked skill installs

## Summary

`spec skill sync` installs skills as symlinks to their resolved source
instead of copying files: repo skills (`repo` kind) get relative links
inside the repo, library skills get absolute links to
`~/.config/spec/skills/`. The managed global `spec` skill normally links
to its physical library copy too; only the embedded bootstrap fallback or
a platform link failure still materializes as a file copy. Skill content
consumers therefore always see the current source without a manual `sync`.

## Motivation

Copied installs are snapshots: every library edit silently ages every
installed copy until someone runs `spec skill sync`, and the harness
keeps acting on stale guidance. Links make "installed" mean "resolved
live" — for a global library skill, `~/.claude/skills/<name>` →
`~/.config/spec/skills/<name>` stays current forever; for a repo skill,
`.claude/skills/<name>` → `../../.spec/skills/<name>` survives repo
moves and is still per-machine (targets are gitignored).

## Requirements

Addresses: REQ-016, REQ-017

## Design

- Install per resolved `skillSource.kind`:
  - `repo` → symlink `<target>/<name>` → relative path to
    `.spec/skills/<name>` (e.g. `../../.spec/skills/x` from
    `.claude/skills/`), so a repo move doesn't break it.
  - `library` → symlink `<target>/<name>` → absolute
    `librarySkillDir(name)` (repo and `--global` installs alike).
  - `built-in` (`dir == ""`) → unchanged file copy; the FEAT-025
    freshness check still applies to it. This covers only the embedded
    bootstrap fallback before the physical library is seeded — once the
    managed library copy exists, `spec` links like any library skill.
- Install inspection uses `os.Lstat`: a correct link reports `current`;
  a missing entry `missing`; a real directory where a link is expected
  reports `copied`; differing content reports `stale`. The summary
  listing renders an exact copy fallback as `current` rather than
  repeating non-actionable `target:copied` annotations, while detailed
  inspection (`spec skill diff`) retains the distinct `copied` form.
  An exact copy is a supported fallback install, not a warning or
  failure: link creation can legitimately fail (notably Windows
  privileges), and the copy still serves current content. `sync`
  nevertheless upgrades an exact copy in place when linking works
  (contents equal → replace with link; differing → `stale`, needs
  `--force`, same clobber rule as today). This upgrade applies only to
  repo installs: global sync preserves recorded copy form (FEAT-077).
- A link failure (Windows privileges, cross-device targets) falls back
  to the copy path with a note — sync never fails over linking.
- `rm`/`unuse`/stale-cleanup remove the link itself (`os.RemoveAll` on
  a symlink removes the link, not the target); foreign dirs are still
  reported, not touched.
- When resolution changes (e.g. `adopt` forks library → repo), sync
  re-points the link — an existing link to a different source is
  replaced for known repository transitions. At user level, a link
  that does not match the recorded managed install is preserved and
  reported (FEAT-077).

## Acceptance Criteria

- [x] Repo skills install as relative symlinks into the repo target dirs; content reads through the link live
- [x] Library skills install as absolute symlinks to the library, repo and --global alike
- [x] Managed spec library installs link like other library skills; only the embedded bootstrap fallback copies and keeps content-staleness checks
- [x] Editing the library source changes what `.claude/skills/` serves without running sync
- [x] install inspection reports missing/link/copied/stale correctly; exact copies pass as valid fallback installs and render as current in summary output, while detailed diff output retains the copied form; repo sync upgrades equal-content copies to links when possible, while global sync keeps verified copies
- [x] Link failure falls back to copy, not an error
- [x] adopt/use/unuse/rm move links correctly; RemoveAll never touches the source dir
- [x] Tests cover link creation, live-read, legacy-copy upgrade, and clobber protection (FEAT-077 injects a link failure to test the copy fallback)
