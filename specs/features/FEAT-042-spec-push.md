---
covers: [push.go, commands.go, main.go, help.go, completion.go]
created: 2026-11-25
id: FEAT-042
status: implemented
title: spec push — Go-native push with coverage enforcement
type: feature
depends_on: [FEAT-036, FEAT-037]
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
- Push range: `origin/<branch>..HEAD` when the remote ref exists, else
  commits not on any remote (`HEAD --not --remotes`) — same rule the
  hook uses for new branches/tags.
- On refusal, the error names the unattested commits and explains how to
  fix (update a spec, re-commit with a trailer/prefix, or SPEC_SKIP) —
  same guidance the hook prints.
- On pass, `git push origin <current-branch>`; detached HEAD or no
  remote is a clear error. With the default push only, a tracking ref
  that already contains HEAD is an honest no-op (`already up to date`)
  and skips the gate plus push. That fast path never applies to
  `--force` — HEAD being an ancestor can mean the remote is ahead and
  the user explicitly wants to rewind it — nor to a configured
  `push_command`, which may carry side effects beyond the git push.
- `push_command:` in **repo** config (deliberately not merged — a global
  template could redirect every repo's pushes at once) replaces the push
  invocation for `spec push` and `spec release` (branch and tag pushes
  alike) — argv template, no
  shell, `{ref}`/`{branch}` expand to the ref being pushed. The gate
  reads the remote out of `git push <remote> ...` templates; anything
  else falls back to checking commits not on any remote.

## Acceptance Criteria

- [x] `spec push` pushes a spec-covered range without complaint
- [x] An uncovered push whose commits all carry trailers or non-feat prefixes pushes
- [x] An uncovered push with unattested commits refuses, naming them; `SPEC_SKIP=1` bypasses
- [x] The check runs without any installed git hook (works in repos where hooks are absent or a POSIX shell is unavailable)
- [x] Detached HEAD and missing origin produce clear errors
- [x] `push_on_commit: true` (repo config only) makes `spec commit` run this same gated push after a successful commit; a refused push leaves the commit in place
- [x] `push_command: git push <remote> {ref}` redirects both `spec push` and `spec release` pushes; `{ref}`/`{branch}` expand to the pushed ref
- [x] A default push where the tracking ref already contains HEAD reports `already up to date (<remote>/<branch>)` and skips gate+push — never a misleading "pushed"; configured `push_command`s always run because they may have side effects
- [x] `spec push --force` pushes `--force-with-lease` (never bare `--force`), including when the remote is ahead and must be rewound: injected after `git push` for parseable commands, `{force}` placeholder expands for templates that name it, non-git `push_command` errors demanding `{force}` — the gated path owns force so a rebase/amend never pushes you to raw `git push` (which skips the coverage gate). `spec release` never forces
