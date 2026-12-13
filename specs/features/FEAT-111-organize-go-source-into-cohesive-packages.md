---
created: 2026-12-13
id: FEAT-111
status: draft
title: Organize Go source into cohesive packages
type: feature
---

# Organize Go source into cohesive packages

## Summary

The Go source is 116 flat files in one `package main` at the repository root
(~43k lines), with a 2,380-line `commands.go` god file. It is navigable but
unstructured: unrelated concerns sit side by side, and the largest files mix
several command families. This feature reorganizes the source into cohesive
packages **without changing behavior or the CLI**, and — because the move
rewrites the very files that `covers:` entries name — treats migrating spec
coverage as a first-class part of the work rather than collateral damage.

## Motivation

Orientation cost is rising: new contributors and agents must read the whole
root to find where a command lives, and `commands.go` invites accidental
coupling because everything can reach everything. Splitting it makes ownership
and boundaries visible.

The risk is not runtime breakage — the compiler and `go test ./...` guard the
move. The risk is **spec drift**: 62 specs list `commands.go` in `covers:`, and
113 specs have `covers:` lines overall. Naively moving or splitting files
would flag dozens of specs stale at once and bury real drift in noise. So the
plan must migrate coverage in lockstep with the moves.

## Requirements

Addresses: (none yet — this is a structural refactor with no new behavior; add
a REQ only if the package layout becomes a documented architectural rule)

## Design

### Target shape (proposal, refine before executing)

Keep the diff mechanical per phase. Each phase moves one cohesive cluster,
updates that cluster's `covers:` entries, and runs full verification.

Candidate packages (names indicative, not final):

- `internal/spec` — spec loading, frontmatter, store, templates (`store.go`,
  `frontmatter.go`, `templates.go`, `placeholders.go`, `specdiff.go` …).
- `internal/git` — drift, git repo loading, commit/push plumbing
  (`drift.go`, `driftcmd.go`, `commit.go`, `push.go`, `prepush.go`,
  `worktree.go`, `specdiff` git bits).
- `internal/agent` — agent resolution/execution, apply, review, acceptance
  (`agent.go`, `agentconfig.go`, `applyjournal.go`, `review.go`,
  `acceptance.go`, `commands.go` apply/review pieces).
- `internal/skills` — skill sync/ownership/model catalog (`skill*.go`,
  `devin_models` test data).
- `internal/web` — http UI/server (`web.go`, `view.go`, `assets/`).
- `internal/cli` — command dispatch and the split `commands.go` families.
- `main.go` stays at root and wires packages together.

`commands.go` should be split by command family (spec lifecycle, apply/agent,
skills, facts, graph/diff, inbox) as its own phase.

### Package-boundary mechanics

- Today everything is `package main`; moving a file into a subdir forces a
  real package, so identifiers used across the new boundary must be exported
  (or kept behind thin `internal/...` facades). Expect a large but mechanical
  export pass.
- Prefer `internal/` so nothing leaks into a public API.
- Keep tests next to their package. Test helpers currently shared across the
  flat package (`setupRepo`, `gitInit`, `writeFile`, `liveFeature`) must move
  to a small `internal/testutil` or be duplicated per package.

### Coverage migration (the part that actually bites)

Because `covers:` names concrete paths, every move changes which spec "covers"
what. The rule for each phase:

1. Record the intended `Spec Impact` before the move (this feature + any spec
   whose `covers:` changes).
2. Move files in one commit; update every affected `covers:` entry from the
   old path to the new path(s) in the same commit (use `spec diff` to find
   them).
3. `spec verified` any still-accurate spec whose file was only relocated, and
   update the ones whose described behavior actually changed.
4. Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and `spec verify` before
   the next phase. Do not batch phases that touch the same `covers:` set.

Do **not** shrink `covers:` to silence drift; relocate entries, don't delete
them.

### Non-goals

- No behavior or CLI-surface change. `spec <cmd>` output stays identical.
- No new abstraction layers purely for "cleanliness".
- No dependency changes; module stays `github.com/blindly/spec`.
- Not a benchmark for rewrite; this is a move-and-split, not a redesign.

## Acceptance Criteria

- [ ] A written, agreed package map and phase order exists before any move.
- [ ] Each phase moves one cohesive cluster, keeps `go test ./...` green, and
      runs `spec verify` at the end of the phase.
- [ ] Every affected spec's `covers:` entry is relocated to the new path in the
      same change; no entry is deleted to silence drift; `spec check` is clean
      with no new stale warnings.
- [ ] `commands.go` is split by command family; no single Go file remains a
      mixed-family god file.
- [ ] `main.go` at root remains the only `package main`; all other code lives
      under `internal/` packages.
- [ ] CLI behavior and existing tests are unchanged (same commands, same
      output contracts, including ADR-006 JSON).
