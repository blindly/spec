---
covers: [main.go, internal/cmdskill/skill.go, internal/cmdskill/init.go, internal/repo/pointers.go, internal/cmdupdate/update.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md, internal/repo/templates.go, skills/payload.go, skills/spec/SKILL.md, internal/cmdskill/spec_integration_test.go, internal/cmdskill/prepush_integration_test.go, internal/cmdskill/prepush_test.go, prepush_test.go, internal/cmdskill/hooks.go, internal/cmdskill/hooks_integration_test.go, internal/cmdskill/hooks_test.go, internal/skills/files.go, internal/skills/registry.go]
created: 2026-12-02
depends_on: [FEAT-036, FEAT-052]
id: FEAT-053
status: implemented
title: spec sync — canonical generated-integration sync
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec sync — canonical generated-integration sync

## Summary

`spec sync` is the canonical command for regenerating spec-managed
repository integration state: skill installs, generated ignore/pointer
files, and the managed git hooks. `spec skill sync` remains supported as
the compatibility spelling, but user-facing guidance points at `spec sync`
when the whole repo integration state is meant.

## Motivation

Repo sync grew inside `spec skill sync`, so a command whose name promises
skill maintenance also installs and refreshes git hooks. That is confusing
when hook problems surface: users are told to run a skill command to repair
git integration. The installed hooks cannot be committed because they live
under `.git/hooks/` (FEAT-054 later added committed repo hook sources under
`.spec/hooks/`), so they do need a regeneration entry point — but that entry
point should be named for the broader generated-integration sync it performs.

## Requirements

Addresses: REQ-014, REQ-017

## Design

- Add top-level `spec sync [--force] [--quiet]` for repository-scope
  generated state. It runs the same repo sync machinery as `spec skill
  sync`: skill installs plus the repo housekeeping that sync already owns
  (`.gitignore` entries, agent pointer files, and the resolved managed
  git hooks). The hook step installs nothing and reports the disabled state
  when git reports a null-device `core.hooksPath`.
- Sync inserts or refreshes one marker-delimited creation guide in
  `AGENTS.md`, preserving all text outside the markers. A missing file
  gets the standard starter instructions. Sync can adopt an exact copy of
  the previous starter guide. Malformed markers produce an error. An
  existing `CLAUDE.md` continues to be preserved.
- `spec sync --all-repos` runs repo sync for each valid local root in the
  user registry. It reports which agent instruction files changed and
  continues past individual failures, returning an error if any repo fails.
  It can run outside a repo and is mutually exclusive with `--global`.
- `spec sync --global` is the canonical user-level spelling for the global
  skill sync exposed as `spec skill sync --global`. It reconciles managed
  operational sources and user-level installs using FEAT-077's version and
  ownership checks; `--force` does not bypass them.
- `spec skill sync` remains fully supported for compatibility. It is not
  narrowed in this change: existing automation and older instructions must
  continue to repair hooks as well as skills. The canonical documentation,
  status, check, and update remediation text nevertheless prefer `spec
  sync` when referring to the repo-wide integration state.
- `spec sync --no-hooks` performs the full repo sync minus git-hook
  writes — skill installs, `.gitignore` entries, and agent pointers still
  regenerate. It is also honored under `--all-repos`. `spec update`'s
  post-update repo resync passes it (TASK-033): refreshing the cwd repo's
  skill state must not install or refresh hooks in a repo the update
  merely ran from; `spec sync`/`spec init` remain the hook installers.
- `spec update` invokes the new canonical command through the just-installed
  binary (`spec sync --no-hooks` in a repo, `spec sync --global` for user
  state).
- This is an interface migration, not a second sync implementation. There
  must be no divergence between `spec sync` and the compatibility path.

## Acceptance Criteria

- [x] `spec sync` regenerates repo skill installs and installs/refreshes
  the resolved managed git hooks in a git repository (the three built-in
  defaults plus any `.spec/hooks/` additions/overrides), unless hooks are
  disabled through a null-device `core.hooksPath`; refreshed hidden-command
  trampolines include explicit version-skew handling for older spec binaries,
  and sync defers replacement of non-delegating legacy hooks those binaries cannot run
- [x] `spec sync --force` and `--quiet` preserve the existing repo sync
  flag semantics; `--no-hooks` skips git-hook writes while skills and
  pointers still sync (also under `--all-repos`), and `spec update`'s
  repo resync uses it
- [x] `spec sync --global` performs the same user-level sync as
  `spec skill sync --global`
- [x] `spec skill sync` remains accepted and behaviorally equivalent for
  compatibility
- [x] Help, completion, README, generated agent guidance, status/check
  remediation, and update notes use `spec sync` as the canonical spelling
- [x] Tests cover command dispatch, hook refresh, flag parsing, and the
  compatibility spelling
- [x] Sync adds and refreshes the managed guide, preserves surrounding
  instructions, and is idempotent.
- [x] Bulk sync handles registered roots with spaces, skips missing repos,
  and reports individual failures while continuing.
