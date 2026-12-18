---
covers: [internal/config/config.go, internal/cmdgit/commit.go, internal/git/git.go, internal/cmdskill/prepush.go, internal/cmdskill/hooks.go, internal/maintenance/pipelines.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/cmdgit/precheck_test.go, internal/maintenance/precheck_test.go, internal/git/hooks.go]
created: 2026-11-25
depends_on: [FEAT-037, FEAT-036]
id: FEAT-041
status: implemented
title: Pre-commit checks
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Pre-commit checks

## Summary

`pre_commit:` in `.spec/config.yml` declares cheap checks (`ruff check`,
`biome check`, `tsc --noEmit`, `gofmt -l`) that `spec commit` runs before
staging — and a spec-managed `pre-commit` git hook runs for plain
`git commit` too. The full suite stays in `verify:`, which `spec commit`
can additionally run on demand with `--verify`.

## Design

- `pre_commit: [cmd, ...]` is a list of command strings (no path mappings).
  Like the commands in `verify:`, these run as plain argv, no shell,
  quotes group args; merged config (repo overrides global).
- `spec commit` runs every `pre_commit` command before stamping VERSION
  or staging. Any failure prints the command's output and aborts the
  commit with exit non-zero — nothing is staged, nothing stamped.
  `--no-check` skips the pass for one commit; `--verify` also runs the
  full `verify:` list, regardless of path mappings (FEAT-098).
- `spec precheck` runs the `pre_commit` list standalone — the entry point
  the git hook calls, and a way to test checks without committing.
- A spec-managed `pre-commit` hook is a POSIX-sh trampoline that execs
  `spec precheck` — no bash dependency, so Git for Windows can run it.
  If the `spec` binary isn't on PATH it warns and passes (fail open):
  the enforced path is `spec commit`; a missing binary must not brick
  commits. The hidden `spec hook` trampolines use the same explicit
  version-tolerance model, but with their own failure policy: advisory
  commit-msg skips while enforcing pre-push fails closed with guidance.
  Hook sync also avoids replacing a non-delegating legacy managed hook when
  the PATH binary cannot run the hidden-command trampoline.
- Foreign pre-commit hooks are never clobbered — same ownership contract
  as the other managed hooks. A committed `.spec/hooks/pre-commit` source
  (FEAT-054) is the supported repo override and replaces the embedded
  trampoline wholesale; it must invoke `spec precheck` itself if these
  checks should remain active. Hook installation follows the shared
  null-device `core.hooksPath` behavior: when git reports disabled hooks,
  no pre-commit hook is installed and check reports enforcement inactive.
- Distinction from `verify:` is deliberate: `pre_commit` is fast checks
  worth paying per commit; `verify` is the heavyweight suite (tests) run
  by bare `spec verify`, post-apply, or `spec commit --verify`. Targeted
  `spec verify <id>` and `spec verify --changed` give interim feedback only.

## Acceptance Criteria

- [x] `spec commit` runs configured `pre_commit` commands and aborts on failure, naming the failing command
- [x] `--no-check` skips `pre_commit` for one commit
- [x] `--verify` additionally runs the `verify:` list
- [x] `spec precheck` runs the list standalone; exit non-zero on failure; friendly message when unconfigured
- [x] The managed `pre-commit` hook is a POSIX-sh trampoline that execs `spec precheck`, warns and passes when `spec` is not on PATH **or predates the `precheck` command** (version-tolerant — an old binary must not block commits), and never clobbers a foreign hook
- [x] `pre_commit` uses merged config and plain argv with no shell or path mappings
