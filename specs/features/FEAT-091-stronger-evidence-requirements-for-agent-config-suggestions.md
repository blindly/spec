---
covers: [internal/agent/catalog.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmdconfig/devin_models_test.go]
created: 2026-12-10
depends_on: FEAT-051
id: FEAT-091
promoted_from: IDEA-027
status: implemented
title: Stronger evidence requirements for agent config suggestions
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Stronger evidence requirements for agent config suggestions

## Summary

Agent-generated `spec config suggest` lines must cite concrete, locally
checkable evidence — not just any trailing `# reason`. Each suggestion needs
at least one citation spec can verify against the repository (a repo-relative
file or directory, a `package.json` script, a Makefile target, or a binary on
PATH); lines without one are dropped per line with a warning, and a response
where nothing verifies falls back to deterministic detection. Cached
suggestions are re-validated against the current repo before reuse.

## Motivation

Today any prose reason satisfies the parser, so "standard Go project" passes
without identifying anything in the repository that supports the value. Since
suggestions propose commands the user may later run or apply, a citation must
support the suggested value — naming a path that exists but says nothing about
it is not enough, and a plausible guess is worse than the deterministic
detection fallback that always cites real files.

## Requirements

Addresses: REQ-020

## Design

- Keep the `key: value  # evidence` output format. The prompt now requires
  evidence to cite checkable sources: repo-relative paths or directories
  (e.g. `go.mod`, `.github/workflows/ci.yml`, `.spec/`), structured details
  (`package.json: scripts.build`, `Makefile: test target`), or a binary
  (`claude on PATH`). Multiple citations are comma- or `+`-separated. Bare
  prose reasons are dropped.
- `suggestionsFromAgent` takes the repo root and returns the kept suggestions
  plus the rejected lines. Per line:
  - `X on PATH` verifies via `exec.LookPath`.
  - A path-like token (contains `/`, has a manifest/config extension, or is a
    known manifest name) must resolve inside the repo — a regular file or
    directory. Bare workflow filenames (`ci.yml`) also resolve under
    `.github/workflows/`. Absolute paths and `..` escapes fail.
  - `package.json: scripts.<name>` additionally requires that script to
    exist; `Makefile: <name> [target]` requires a literal rule for it.
  - Items with no checkable token are unverifiable prose: they neither
    verify nor fail the line.
  - The line is kept when at least one citation verifies and no checkable
    citation fails; otherwise it is rejected.
- Rejected agent lines are reported on stderr (`dropping <key>: <reason>`)
  so nothing is silently hidden. When every line is rejected (or none
  parse), the existing detection fallback and output dump still apply.
- `readSuggestCache` runs the same validation on cached evidence, so a
  citation that went stale (file deleted, script renamed) drops the
  suggestion rather than applying outdated claims.
- The deterministic path (`suggestConfig`, `cleanSuggestion`) already emits
  this citation vocabulary and is unchanged.
- Synthesized commands: when several citations back one value, they all
  appear in the reason; one verifiable citation is the minimum, stricter
  semantic matching of command text to evidence stays out of scope.

## Acceptance Criteria

- [x] Agent line citing an existing repo file is kept and displays the
      citation; a line with prose-only evidence ("standard Go project") is
      rejected with a stderr warning naming the dropped key.
- [x] Citations to missing files, `..`/absolute paths, absent package.json
      scripts, or nonexistent Makefile targets fail verification.
- [x] `X on PATH` verifies against the actual PATH; `package.json:
      scripts.X` and `Makefile: X` verify the named script/target.
- [x] A response where no line verifies warns and falls back to detection;
      per-line rejection never discards the whole response while at least
      one line verifies.
- [x] Cached suggestions whose evidence no longer verifies are dropped on
      `readSuggestCache` instead of being applied.
- [x] FEAT-051 describes the evidence requirement; prompt text teaches the
      citation format.
