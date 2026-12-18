---
covers: [internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmdconfig/configcmd.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md]
created: 2026-12-01
id: FEAT-051
status: implemented
title: spec config suggest — repo-detected config entries
type: feature
---

# spec config suggest — repo-detected config entries

## Summary

`spec config suggest [--apply [--include-risky]]` proposes `.spec/config.yml` entries
(`build`, `verify`, `pre_commit`, `deploy`, `clean`, `agent`, `release`)
each with its evidence. For keys other than `clean`, a configured agent
inspects the codebase and emits `key: value  # evidence` lines whose
evidence must verify against the repo (FEAT-091); without an
agent (or on agent failure/unparseable output) it falls back to
deterministic detection — manifests, CI workflows, lockfiles, Makefile
targets, agent CLIs on PATH. Cleanup suggestions always use deterministic
root evidence, even when an agent supplied the other keys (FEAT-089).
Keys already set in the effective config are reported as configured, not
re-suggested. `--apply` appends only missing checks/local-write keys to
`.spec/config.yml`, reusing the cached scan (`.spec/suggest.cache`,
deleted when fully consumed) rather than re-running the agent. Advisory model guidance
uses Freehand’s local catalog (FEAT-075), Devin’s account catalog
(FEAT-079), or a note that Claude resolves configured models at launch
without a local catalog (FEAT-080). The guidance is separate from the
applyable flat-key suggestions: model/effort settings are never auto-applied.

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
  lines whose evidence cites checkable sources) run in the repo root.
  `suggestionsFromAgent` parses the lines:
  allowlisted keys only (build/verify/pre_commit/deploy/agent/release),
  first wins on dupes, scalars for list keys wrapped in `[v]`, list
  values normalized through `parseList` (item quotes stripped — agents
  write `["npm run build", …]`), trailing ` # …` becomes the reason.
  Per FEAT-091, each line's evidence must contain at least one locally
  verifiable citation (repo-relative file/dir, `package.json: scripts.X`,
  `Makefile: X`, or `X on PATH`) with no checkable citation failing;
  weak lines are dropped per line with a stderr warning, and cached
  suggestions are re-verified on read. Per FEAT-093, suggestions are then
  normalized for package-manager consistency: in a repo pinned to pnpm,
  yarn, or bun, leading `npm run <script>`/`npm <script>`/`npx <tool>`
  shapes are rewritten to the pinned manager's equivalent with an audit
  note, and the cache stores the normalized form.
  Agent error or zero surviving lines → warn to stderr and fall back,
  exactly like draft's heuristic path.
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
    (claude, devin, gemini, codex, aider, opencode, amp, cline, vibe,
    freehand) → `agent: <name>`.
  - **Release** — `release: true` only when a VERSION file coexists with
    actual release machinery: a `release*` workflow, workflow content
    with GOOS/GOARCH cross-compile or goreleaser/gh-release steps, a
    `.goreleaser.yml`, or a Makefile `release:` target. VERSION alone is
    not evidence — libraries stamp it too; release is for binaries that
    tag.
  - Spec-managed repos always get `spec validate` and `spec check`
    appended to the `verify:` suggestion.
- **Cleanup** — root `package.json` string `scripts.clean` and literal root
  `Makefile` `clean` rules support package-manager `run clean` and `make clean`,
  respectively. Keep package script first and revalidate cached candidates
  before showing or applying them. An effective `clean: []` is already
  configured. Warn that the suggested commands may delete files and need
  review; applying the config does not invoke `spec clean`.
- FEAT-090 adds derived expected-effect classes and short explanations to
  fresh suggestions. Classifications are by key, not safety guarantees;
  wrappers and misleading commands can have effects beyond the class.
  Default apply allows checks (`verify`/`pre_commit`) and local writes
  (`build`); `clean`, `deploy`, `release`, `agent`, and unknown keys need
  explicit `--apply --include-risky`. No prompts or command execution are
  introduced. Classifications are recomputed for agent and cached candidates.
- Output lists each suggestion as `key: value   # reason` (e.g.
  `# .github/workflows/ci.yml: go build -o spec .`), then an
  `Already configured:` section listing effective values.
- `--apply` appends a `# suggested by spec config suggest` block
  containing only eligible unset keys — never rewrites existing lines, idempotent
  on re-run. Per FEAT-092 each appended key carries its evidence as a `#`
  comment above it (whitespace-collapsed, omitted when empty). Each scan is cached at `.spec/suggest.cache` (30-minute
  TTL): `--apply` reuses the previous scan instead of re-running the
  agent — a scan is expensive and the review-then-apply flow shouldn't
  pay for it twice. A fully consumed apply deletes the cache; partial apply
  retains skipped candidates for later opt-in. All-skipped apply changes
  neither config nor cache. While it
  exists it's gitignored via an anchored `/.spec/suggest.cache` entry
  (same treatment as secrets.yml).
- Requires a spec-managed repo (`mustStore`) — suggest configures
  `.spec/config.yml`, so running outside one is meaningless and fails
  naming `spec init`.
- No shell needed beyond argv commands; multi-word commands with quoting
  (`sh -c 'test -z "$(gofmt -l .)"'`) are emitted exactly as config.yml
  expects.

## Acceptance Criteria

- [x] configured agent → its `key: value` lines win (scalar values wrap
      in `[v]`; unknown keys and dupes dropped); only cleanup detection
      still runs
- [x] agent error or unparseable output → stderr warning + detection
      fallback
- [x] go repo with a ci.yml running `go build -o spec .` / gofmt / vet /
      tests → build, pre_commit, verify suggestions cite those steps
- [x] manifests without CI → ecosystem-default suggestions (cargo, npm
      scripts, ruff/pytest)
- [x] set keys report as already configured; `--apply` writes only missing
      keys and is idempotent; `--apply` after a scan reuses the cached
      result (agent runs once)
- [x] a VERSION file + release machinery (release workflow, GOOS/GOARCH
      CI, goreleaser, Makefile release target) → `release: true`;
      VERSION alone → nothing. Known agent binary on PATH → `agent:`
- [x] outside `.spec/` → error naming `spec init` (suggest configures a
      spec-managed repo)
