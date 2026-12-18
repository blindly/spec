---
covers: [internal/cmdgit/push.go, internal/cmdcheck/validate.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, internal/git/git.go, internal/git/coverage.go]
created: 2026-11-25
depends_on: [FEAT-036, FEAT-037]
id: FEAT-042
status: implemented
title: spec push — Go-native push with coverage enforcement
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# spec push — Go-native push with coverage enforcement

## Summary

`spec push` pushes the current branch to `origin` after running the
pre-push spec-coverage check **in-process**. It's the third leg of the
spec-owned flow (`spec commit` → `spec push` → `spec release`) and makes
enforcement independent of the installed hook — no `.git/hooks`, no
shell requirement, identical semantics on Windows.

## Design

- The check mirrors `pre-push` exactly: files changed in the push range
  outside `specs/`/`.spec/` with no `specs/` change are allowed only when
  every new commit attests spec-neutrality via a `Spec-Exempt:` trailer
  or a non-`feat:` conventional-commit prefix (merges exempt — content
  vetted via parents). `SPEC_SKIP=1` bypasses, same as the hook.
  `spec push --force` is also a one-shot bypass: the explicit force flag
  skips the coverage gate as well as forcing the push. That escape is
  `spec push`-only because git's pre-push hook protocol does not tell a
  hook whether the user passed `--force`.
- Because the gate has already run in-process, the child push environment
  carries `SPEC_SKIP=1` for spec-managed hooks only. This prevents a stale
  or version-skewed hook trampoline from re-running (or failing) the same
  check; it does not bypass foreign hooks, and it is not a coverage bypass
  because `spec push` itself is the enforcement point.
- Push range: compare HEAD against the configured destination branch's
  local remote-tracking ref when it exists. For example, pushing
  `feature/test:feature/update` to `origin` checks
  `origin/feature/update..HEAD`. When that tracking ref is unavailable,
  check commits not on any remote (`HEAD --not --remotes`).
- On refusal, the error names the unattested commits and explains how to
  fix (update a spec, re-commit with a trailer/prefix, use SPEC_SKIP,
  or retry as `spec push --force`). The hook prints the same guidance
  except for `--force`, which raw git hooks cannot detect.
- On pass, `git push origin <current-branch>`; detached HEAD or no
  remote is a clear error. The push itself is the authoritative no-op
  check: spec never trusts a possibly stale local remote-tracking ref to
  skip the push. Child output is captured while it streams, so git's own
  `Everything up-to-date` report still produces the honest
  `already up to date` confirmation. Configured `push_command`s always
  run because they may carry side effects beyond the git push.
- `push_command:` in **repo** config (deliberately not merged — a global
  template could redirect every repo's pushes at once) replaces the push
  invocation for `spec push` and `spec release` (branch and tag pushes
  alike) — argv template, no
  shell, `{ref}`/`{branch}` expand to the ref being pushed. The gate
  reads the remote and destination branch out of `git push` templates
  after skipping normal push options (for example `-u`/`--set-upstream`); anything else falls
  back to checking commits not on any remote.
- Successful pushes are observable. The child command's stdout and stderr
  stream through instead of being swallowed, so git's own `To ...` and
  `source -> target` output is visible. The confirmation also names the
  pushed source, target, and remote for parseable `git push <remote>`
  commands (`master -> master (origin)`); opaque non-git `push_command`s
  are identified as such and rely on their own streamed output for detail.

## Acceptance Criteria

- [x] `spec push` pushes a spec-covered range without complaint
- [x] An uncovered push whose commits all carry trailers or non-feat prefixes pushes
- [x] An uncovered push with unattested commits refuses, naming them; `SPEC_SKIP=1` bypasses, and `spec push --force` bypasses once with a visible note
- [x] The check runs without any installed git hook (works in repos where hooks are absent or a POSIX shell is unavailable); after the in-process gate, spec-managed hooks are skipped in the child push so stale trampolines cannot block a first-party push
- [x] Detached HEAD and missing origin produce clear errors
- [x] `push_on_commit: true` (repo config only) makes `spec commit` run this same gated push after a successful commit; a refused push leaves the commit in place
- [x] `push_command: git push <remote> {ref}` redirects both `spec push` and `spec release` pushes; `{ref}`/`{branch}` expand to the pushed ref
- [x] Successful pushes stream the child command's output and confirm source, target, and remote for parseable git pushes, including common option forms such as `-u`; opaque custom commands stream their output and are labeled `push_command`. Push failures do not echo the full argv, so credentials embedded in a custom command are not copied into error output
- [x] A push where the remote already contains HEAD reports `already up to date (<remote>/<branch>)` based on the actual push result — never a misleading "pushed", and never a false no-op based on a stale remote-tracking ref; configured `push_command`s always run because they may have side effects
- [x] `spec push --force` pushes `--force-with-lease` (never bare `--force`), including when the remote is ahead and must be rewound: injected after `git push` for parseable commands, `{force}` placeholder expands for templates that name it, non-git `push_command` errors demanding `{force}`. The flag doubles as the explicit one-shot coverage bypass so rebased or amended spec-neutral work does not require shell-specific environment-variable syntax; raw git hooks still enforce because their protocol cannot expose force. `spec release` never forces
- [x] A redirected push uses the destination tracking ref and cannot count a spec change already on that destination as part of the incoming update
