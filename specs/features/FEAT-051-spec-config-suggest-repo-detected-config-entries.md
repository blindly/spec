---
covers: [suggest.go, suggest_test.go, commands.go, help.go, completion.go, README.md]
created: 2026-12-01
id: FEAT-051
status: accepted
title: spec config suggest — repo-detected config entries
type: feature
---

# spec config suggest — repo-detected config entries

## Summary

`spec config suggest [--apply]` proposes `.spec/config.yml` entries
(`build`, `verify`, `pre_commit`, `deploy`, `agent`, `release`) each with
its evidence. Agent-first: a configured agent inspects the codebase and
emits `key: value  # evidence` lines; without an agent (or on agent
failure/unparseable output) it falls back to deterministic detection —
manifests, CI workflows, lockfiles, Makefile targets, agent CLIs on PATH.
Keys already set in the effective config are reported as configured, not
re-suggested. `--apply` appends only the missing keys to
`.spec/config.yml`.

## Motivation

Filling in config today means knowing both the key names and the repo's
conventions — a human/agent has to read `ci.yml`, the README, and the
manifests by hand. The information is already on disk; suggest automates
that reading, and reuses describe.go's detection machinery so the two
commands can't disagree about what the stack is.

## Requirements

Addresses: REQ-020 (repo inspection → suggested config entries).

## Design

- New `suggest` case in `cmdConfig`'s subcommand switch; core logic in
  `suggest.go`.
- **Agent-first**: `resolveAgent` like draft/refine — a configured agent
  gets `suggestPrompt` (read the repo; emit only `key: value  # evidence`
  lines) run in the repo root. `suggestionsFromAgent` parses the lines:
  allowlisted keys only (build/verify/pre_commit/deploy/agent/release),
  first wins on dupes, scalars for list keys wrapped in `[v]`, trailing
  ` # …` becomes the reason. Agent error or zero parsed lines → warn to
  stderr and fall back, exactly like draft's heuristic path.
- **Detection fallback** — `suggestConfig(root string) []suggestion`
  where `suggestion{key, value, reason string}` — pure, testable without
  config side effects. Sources, strongest first:
  - **CI workflows** — `.github/workflows/*.yml` `run:` lines matched
    against known command shapes (`go build|test|vet`, `gofmt`, `cargo
    build|test`, `npm|pnpm|yarn test|build`, `pytest`, `ruff`, `tsc`,
    `make <target>`). Bucketed: build-ish → `build:`, test-ish →
    `verify:`, lint/format-ish → `pre_commit:`.
  - **Manifests** (fallback when no CI hit, and for gaps) — go.mod →
    `go build -o <module basename> .` + `go test ./...` + gofmt/vet
    pre_commit; package.json → pm from `readPnpmHealth`/`inferPM`, scripts
    map build→build, test→verify, lint→pre_commit; pyproject.toml →
    `ruff check`/`pytest`/`uv`/`poetry` from `[tool.*]` + lockfiles;
    Cargo.toml → `cargo build`/`cargo test`.
  - **Makefile** — a `build`/`test`/`lint` target → `make <target>` for
    the matching bucket.
  - **Deploy** — fly.toml → `fly deploy`; netlify.toml → `netlify deploy
    --prod`; vercel.json → `vercel --prod`; wrangler.toml → `wrangler
    deploy`; compose/production manifests are left to the user.
  - **Agent** — first of the known agent names found on PATH
    (claude, devin, gemini, codex, aider, opencode, amp, cline, vibe) →
    `agent: <name>`.
  - **Release** — `release: true` only when a VERSION file coexists with
    actual release machinery: a `release*` workflow, workflow content
    with GOOS/GOARCH cross-compile or goreleaser/gh-release steps, a
    `.goreleaser.yml`, or a Makefile `release:` target. VERSION alone is
    not evidence — libraries stamp it too; release is for binaries that
    tag.
  - Spec-managed repos always get `spec validate` and `spec check`
    appended to the `verify:` suggestion.
- Runs on cwd without a store (like `spec describe`) so it works before
  `spec init`; `--apply` requires `.spec/` and refuses otherwise. A
  globally configured agent still drives the agent path outside `.spec/`.
- Output lists each suggestion as `key: value   # reason` (e.g.
  `# .github/workflows/ci.yml: go build -o spec .`), then an
  `Already configured:` section listing effective values.
- `--apply` appends a `# suggested by spec config suggest` block
  containing only unset keys — never rewrites existing lines, idempotent
  on re-run.
- No shell needed beyond argv commands; multi-word commands with quoting
  (`sh -c 'test -z "$(gofmt -l .)"'`) are emitted exactly as config.yml
  expects.

## Acceptance Criteria

- [x] configured agent → its `key: value` lines win (scalar values wrap
      in `[v]`; unknown keys and dupes dropped); detection does not run
- [x] agent error or unparseable output → stderr warning + detection
      fallback
- [x] go repo with a ci.yml running `go build -o spec .` / gofmt / vet /
      tests → build, pre_commit, verify suggestions cite those steps
- [x] manifests without CI → ecosystem-default suggestions (cargo, npm
      scripts, ruff/pytest)
- [x] set keys report as already configured; `--apply` writes only missing
      keys and is idempotent
- [x] a VERSION file + release machinery (release workflow, GOOS/GOARCH
      CI, goreleaser, Makefile release target) → `release: true`;
      VERSION alone → nothing. Known agent binary on PATH → `agent:`
- [x] works outside `.spec/` (suggest only); `--apply` outside → clear
      error naming `spec init`
