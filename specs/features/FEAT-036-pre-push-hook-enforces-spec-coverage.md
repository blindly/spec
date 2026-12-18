---
covers: [internal/cmdskill/prepush.go, internal/cmdskill/hooks.go, internal/cmdskill/prepush_integration_test.go, internal/cmdskill/prepush_test.go, prepush_test.go, internal/cmdskill/hooks_integration_test.go, internal/cmdskill/hooks_test.go, internal/cmdskill/skill.go, internal/cmdskill/init.go, main.go, internal/cmdcheck/check.go, internal/repo/templates.go, skills/payload.go, README.md, AGENTS.md, internal/git/hooks.go, internal/git/coverage.go, internal/skills/registry.go]
created: 2026-11-23
id: FEAT-036
status: implemented
title: spec-managed pre-push hook enforces spec coverage
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec-managed pre-push hook enforces spec coverage

## Summary

Every spec-managed repo gets a `pre-push` hook that blocks pushes
changing files outside `specs/` and `.spec/` without a spec change in
the same push — "behavior ships with its spec", enforced at the git
boundary rather than by convention alone.

## Motivation

The spec-driven rule ("a spec must exist before behavior changes") was
social. A generated hook makes it mechanical for every repo that runs
`spec init` or `spec skill sync`, with a clear remediation message.

## Requirements

Addresses: REQ-014

## Design

- **Spec-managed defaults, repo-overridable sources.** The built-in
  hooks are embedded in the binary (`internal/git/hooks.go`) and written to
  `.git/hooks/` by `ensureSpecHooks`, called from `syncSkills` — so
  `spec init`, `spec sync`, and `spec skill sync` install or refresh
  them (`spec update`'s repo resync passes `--no-hooks`, TASK-033) —
  unless git reports a null-device
  `core.hooksPath`, which means hooks are disabled and nothing is installed.
  Installed hooks remain generated output, but
  FEAT-054 adds committed repo sources under `.spec/hooks/`: a same-named
  source replaces the embedded default wholesale, and other valid hook
  names extend the managed set. A replacement `pre-push` must invoke
  `spec hook pre-push` itself if this coverage rule should remain active.
- **Portable trampolines.** Installed hooks use only POSIX `sh` — no
  bash, grep, or bash-specific syntax — because Git for Windows runs
  hooks through its bundled POSIX shell. The `pre-push` and
  `commit-msg` trampolines delegate to hidden Go entrypoints (`spec
  hook pre-push` and `spec hook commit-msg`), so the real logic shares
  the same attestation code as `spec push` and is testable without a
  shell. The hidden-command trampolines probe that interface before
  delegating: a binary too old for `spec hook` makes pre-push fail
  closed with an explicit upgrade-or-`SPEC_SKIP` message rather than an
  internal unknown-command error, while commit-msg skips
  quietly. `pre-commit` delegates to the existing public `spec precheck`.
  During sync, an existing managed hook that does not delegate to `spec hook`
  is treated as a potentially working legacy implementation: if the spec on
  PATH predates the hidden command, sync leaves it in place and warns rather
  than replacing it with a trampoline that cannot run. Already-delegating
  trampolines still refresh so they gain the explicit compatibility failure.
- **Self-maintaining, non-destructive.** A `# managed by spec` marker
  distinguishes ours from a user's: foreign hooks are left alone with
  a note; stale managed hooks refresh; a current one is untouched.
  Non-git directories are a silent no-op.
- **Push-scoped diff.** The hook reads the ref updates git passes on
  stdin: `remote_sha..local_sha` per updated ref, and for new refs the
  commits not on any remote (`--not --remotes`). Deletions are skipped.
- **The rule.** If the union of changed paths contains anything outside
  `specs/` and `.spec/` (config and facts aren't specs) but no
  `specs/` path, the push fails — *unless* every new commit in the
  push attests spec-neutrality, via either a `Spec-Exempt: <reason>`
  trailer (explicit, wins) or a non-`feat` conventional-commit
  subject (`fix:`, `docs:`, `test:`, `chore:`, `refactor:`,
  `perf:`, `style:`, `ci:`, `build:`, `revert:` — `feat:` declares
  behavior work and never attests, nor does a breaking `type!`
  marker). Merge commits are skipped (`--no-merges`) — their content
  is vetted through the parent commits. The failure names the
  offending commits. Strict by design — docs, CI, and metadata
  changes also route through specs or an attestation; a
  `code_paths`-style allowlist is a possible later refinement if the
  strictness proves noisy.
- **Why two attestations.** Exemption is self-attestation the hook
  can't verify, so the mechanism's job is audibility plus deliberate
  friction: the trailer and the type prefix both live in `git log`
  forever, unlike an env var that vanishes. The trailer is the
  explicit, reasoned form and always wins; the conventional-commit
  prefix is the zero-ceremony routine form, accepted once the repo
  adopted conventional commits — earlier the trailer stood alone
  because a prefix meant nothing without a convention holding it.
- **Escape hatch.** `SPEC_SKIP=1 git push` skips the check entirely —
  last resort for spec-neutral bulk changes (typos, refactors,
  test-only sweeps), not a routine alternative to the trailer.
  `spec push --force` is a separate one-shot bypass in the native push
  command; it cannot apply to raw git pushes because git's hook protocol
  does not tell pre-push whether the user passed `--force`. First-party
  push commands run the same gate in-process and then set `SPEC_SKIP` for
  the child push, so their spec-managed hook does not duplicate the check
  or depend on the installed binary understanding the trampoline's hidden
  `spec hook` command. Because
  the enforcement logic now lives in the binary, a missing `spec` on
  PATH makes the pre-push trampoline fail visibly rather than silently
  waive enforcement. The `commit-msg` hook skips when the binary is
  missing or too old to support the hook command.
- **Commit-time coverage.** Both `spec commit` and the managed
  `commit-msg` hook reject staged changes outside `specs/` and `.spec/`
  unless the same commit updates a spec or attests spec neutrality.
  `commit-msg` has access to the final subject and trailers.
  `SPEC_SKIP=1` bypasses the check. The push gate still evaluates the
  full update, including commits created with the commit-time check skipped.
- **Observable.** `spec status` prints
  `Spec hooks: <name>: installed|outdated|missing|unmanaged` for each
  resolved hook (non-git repos omit the line), and `spec check` WARNs
  on any unenforced state — disabled, missing, outdated, or unmanaged hooks
  all mean the rule isn't active.

## Acceptance Criteria

- [x] A push touching files outside `specs/`/`.spec/` without `specs/`
  exits non-zero unless every new commit carries `Spec-Exempt:` or a
  non-`feat:` subject; the failure names the offending commits and
  both remedies; `feat:`/`type!:` subjects are never attestations
- [x] Pushes including a `specs/` change pass; spec-only pushes pass
- [x] New-ref pushes are handled via `--not --remotes`
- [x] `SPEC_SKIP=1` bypasses; foreign hooks are never clobbered
- [x] Hook trampolines tolerate version skew explicitly: pre-push fails closed with upgrade/`SPEC_SKIP` guidance when the installed binary predates `spec hook`; commit-msg skips on incompatible binaries. Sync does not replace a non-delegating legacy managed hook with an incompatible trampoline; it warns and defers the refresh
  (noted instead); stale managed hooks refresh on sync
- [x] Managed hooks are POSIX-sh trampolines with no bash dependency;
  pre-push/commit-msg logic runs in hidden Go entrypoints and is tested
  without bash; a missing `spec` binary fails pre-push visibly while
  commit-msg skips if the binary is unavailable
- [x] The `commit-msg` hook rejects uncovered, unattested code commits and
  stays quiet for covered, exempt, or explicitly bypassed commits
- [x] `spec status` reports each hook's state; `spec check` WARNs
  when the rule isn't enforced (missing, outdated, or foreign)
- [x] `AGENTS.md` template and README document the behavior
- [x] Tests cover install semantics and live enforcement via real
  git commits
