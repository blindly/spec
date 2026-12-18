---
created: 2026-12-10
id: FEAT-093
status: implemented
title: Package-manager-consistent config suggestions
type: feature
depends_on: [FEAT-051, FEAT-091]
covers: [internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go]
---

# Package-manager-consistent config suggestions

## Summary

`spec config suggest` never recommends npm-family commands in a repo that
clearly uses another node package manager. The agent prompt requires honoring
the detected package manager, and a deterministic normalization pass rewrites
simple npm/npx shapes in suggested commands — `npm run X`, `npx …`, and
`npm <script>` for scripts that exist — to the repo's pnpm/yarn/bun
equivalent, noting the rewrite in the output.

## Motivation

A repo pinned to `pnpm@10` with a `pnpm-lock.yaml` (even one whose
`preinstall` forbids npm via only-allow) still gets `deploy: [npx netlify-cli
deploy …]` from the agent. Every citation verifies — the files exist — but
nothing checks the command against the repo's package manager, so the wrong
runner survives FEAT-091's evidence gate. Verification alone can't fix this:
the citation vocabulary has no way to express "wrong pm". Normalization is
cheap, deterministic, and correct for the simple shapes agents actually emit.

## Requirements

Addresses: REQ-020

## Design

- Detect the repo package manager once with the existing precedence
  (`packageManager` field, root lockfiles, npm default). Normalization only
  runs when the result is pnpm, yarn, or bun — an npm or unknown repo is left
  untouched.
- The prompt now requires: use the repo's package manager for every node
  command (`pnpm run`/`pnpm dlx`, `yarn`, `bun run`/`bunx`); never emit npm
  or npx when the repo is pinned to another manager.
- `normalizePMCommands` runs over agent-parsed suggestions before they are
  shown or cached. Per command, argv-token-aware rewrites:
  - leading `npm run <script>` → `<pm> run <script>`
  - leading `npx <args>` → `pnpm dlx` (pnpm) or `bunx` (bun); yarn has no
    equivalent in classic, so npx is left unchanged there
  - leading `npm <script>` where `<script>` is a package.json script and not
    an npm builtin (install, ci, publish, …) → `<pm> <script>`
  - everything else — install/ci invocations, npm buried mid-command,
    `sh -c` payloads — is left unchanged. Conservative beats clever.
- Each rewrite is reported on stderr (`note: rewrote npm→pnpm in deploy:
  …`) so the correction is auditable rather than silent; the cache stores
  the normalized form.
- Detection (`suggestConfig`) is already pm-aware and unaffected; the pass
  is a no-op for it but runs uniformly so cached or hand-written npm shapes
  get the same treatment.

## Acceptance Criteria

- [x] Agent output with `npx netlify-cli deploy` in a pnpm-lockfile repo is
      shown/applied as `pnpm dlx netlify-cli deploy` with a rewrite note.
- [x] `npm run build` → `pnpm run build`; `npm test` rewrites only because
      `test` is a package.json script; `npm ci`/`npm install` are untouched.
- [x] bun repos map npx → bunx; yarn repos rewrite `npm run`/`npm <script>`
      but leave npx alone.
- [x] npm or lockfile-less repos pass commands through unchanged, and
      mid-command or `sh -c` npm occurrences are not rewritten.
- [x] FEAT-051 documents the normalization; prompt text requires pm
      consistency.
