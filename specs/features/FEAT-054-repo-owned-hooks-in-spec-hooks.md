---
covers: [internal/cmdskill/prepush.go, internal/cmdskill/hooks.go, internal/cmdskill/prepush_integration_test.go, internal/cmdskill/prepush_test.go, prepush_test.go, internal/cmdskill/hooks_integration_test.go, internal/cmdskill/hooks_test.go, internal/cmdcheck/check.go, internal/repo/templates.go, skills/payload.go, skills/spec/SKILL.md, README.md, AGENTS.md, internal/cmddoc/help.go, internal/git/hooks.go]
created: 2026-12-02
depends_on: [FEAT-036, FEAT-053]
id: FEAT-054
status: implemented
title: Repo-owned hooks in .spec/hooks
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Repo-owned hooks in .spec/hooks

## Summary

`.spec/hooks/` is the canonical repo-owned namespace for git hook sources.
A repo can add hooks beyond spec's built-in `pre-commit`, `commit-msg`, and
`pre-push` trampolines, or replace one of those defaults with a repo-specific
implementation. `spec sync` materializes the resolved set into the git hooks
directory as generated output while continuing to protect foreign hooks.

## Motivation

The built-in hooks were embedded in the binary and existed only under
`.git/hooks/`. That made the default behavior hard to inspect and gave repos no
spec-native place to add their own hooks. Skills already have a clear layering
model: built-in or library defaults plus repo-owned sources under `.spec/skills/`.
Hooks need the same repo-owned layer, adjusted for git's execution model and
for the higher risk of automatically executing code from a checkout.

## Requirements

Addresses: REQ-014, REQ-021

## Design

- **Canonical source location.** Repo-owned hook source files live at
  `.spec/hooks/<git-hook-name>` and are committed like other repo files. Valid names are lowercase git-hook-style names using letters, digits,
  and hyphens. Unknown but well-formed names install anyway for forward
  compatibility; `spec check` warns that git may not invoke them. Dotfiles,
  files with extensions, directories, and other non-hook-shaped entries are
  ignored with a sync/check warning.
- **Resolution and override.** Resolution starts with spec's embedded defaults
  for `pre-commit`, `commit-msg`, and `pre-push`. A same-named file in
  `.spec/hooks/` replaces the embedded default wholesale, like a repo fork of a
  skill. Replacement is deliberate and inherits none of the built-in behavior
  (including `SPEC_SKIP` handling): a custom `pre-push` that still wants spec
  coverage must invoke `spec hook pre-push` itself, and a custom `pre-commit`
  that still wants configured checks must invoke `spec precheck`. The built-in
  hidden-command trampolines probe for `spec hook` support first: pre-push
  fails closed with upgrade/`SPEC_SKIP` guidance under version skew, while
  commit-msg skips quietly. Sync preserves a non-delegating legacy
  managed hook rather than replacing it with a trampoline the PATH binary
  cannot execute.
- **Additional hooks.** Any other hook-shaped file in `.spec/hooks/` joins the
  managed set, so repos can create hooks such as `post-checkout`, `post-merge`,
  or `prepare-commit-msg` without fighting spec's ownership marker.
- **Generated snapshot, not live execution.** `spec sync` copies the resolved
  payload into `.git/hooks/<name>` (or the worktree-aware hooks directory
  reported by git) and marks ownership in local generated metadata. It never
  symlinks to or executes `.spec/hooks/` in place: hook content must not change
  merely because a branch was checked out. Pulling a hook update therefore
  leaves the installed hook stale until an explicit `spec sync`, and
  `spec status`/`spec check` surface that state. If `core.hooksPath` points
  directly at `.spec/hooks`, sync refuses to use the source directory as its
  own install target and status/check warn instead.
- **Null-device hooks paths mean disabled hooks.** Git documents
  `core.hooksPath=/dev/null` as a way to disable hooks. Spec recognizes that
  spelling — including transient config injected through git's environment —
  plus Windows `NUL` device forms, reports hooks as disabled, and installs
  nothing. Hook-path resolution asks git for an absolute canonical path so a
  POSIX-rooted value is never re-joined beneath the repo on Windows. A
  relative `dev/null` remains a valid custom hooks directory and is not a
  null device. If an older spec already wrote generated hooks to the wrongly
  joined `<repo>/dev/null` path, sync/check warn that the output should be
  removed manually; spec does not delete it automatically.
- **Non-destructive ownership.** Existing foreign hooks are still never
  clobbered. Spec records a hash of each hook payload it installs in local
  metadata under the git hooks directory; legacy embedded hook trampolines are
  also recognized by their `# managed by spec` marker. A managed hook refreshes
  when its source changes. When a custom hook leaves the resolved set, spec
  removes only the byte-identical generated copy it installed; a modified copy
  is left behind and treated as foreign. Removing a same-named repo override
  restores the embedded default on the next sync.
- **Agent-facing documentation.** The embedded `spec` skill explains the
  three built-in hooks, the `.spec/hooks/` override and extension model,
  the wholesale-replacement semantics, and the need to run `spec sync`
  after editing or pulling hook sources.
- **Observability.** `spec status` includes every resolved hook, marking repo
  sources; `spec check` warns for missing, outdated, or unmanaged hooks and for
  ignored/unknown `.spec/hooks/` entries. It also warns when a repo replacement
  for one of the built-ins drops the corresponding spec entry point (`spec
  hook pre-push`, `spec hook commit-msg`, or `spec precheck`). `spec skill
  sync` remains the compatibility path and uses the same implementation.

## Acceptance Criteria

- [x] A repo file `.spec/hooks/post-checkout` is copied to the git hooks dir by
  `spec sync`, executable, and byte-identical to the source payload
- [x] A repo file `.spec/hooks/pre-push` replaces the embedded pre-push
  payload; deleting it and syncing restores the embedded default
- [x] A foreign pre-existing hook is not overwritten when a same-named repo
  hook appears; sync/status/check report it as unmanaged
- [x] Changing a repo hook source makes the installed hook outdated until
  `spec sync`; sync refreshes the generated copy
- [x] Deleting a custom-only hook source removes the byte-identical generated
  hook but leaves a locally modified copy in place
- [x] Invalid hook filenames are ignored with a warning, and unknown
  well-formed hook names produce a check warning but still install
- [x] A `core.hooksPath` pointing at `.spec/hooks` is reported and not used
  as spec's generated install target
- [x] A transient or persistent null-device `core.hooksPath` disables hook
  installation cleanly: sync/status/check report the disabled state and no
  repo-local `dev/null` directory is created
- [x] Windows `NUL` device spellings are recognized while a relative
  `dev/null` hooks directory remains valid configuration
- [x] Provable accidental generated output under `<repo>/dev/null` is
  reported for manual cleanup, never deleted automatically
- [x] Existing built-in hook behavior, status/check reporting, and the
  `spec skill sync` compatibility spelling remain covered by tests
- [x] The embedded `spec` skill documents what the built-in hooks do and
  how repos override or extend them with `.spec/hooks/`
