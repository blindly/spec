---
covers: [internal/agent/catalog.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmdconfig/devin_models_test.go]
created: 2026-12-10
depends_on: [FEAT-051, FEAT-091]
id: FEAT-092
promoted_from: IDEA-022
status: implemented
title: Evidence-preserving config suggestion apply
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Evidence-preserving config suggestion apply

## Summary

`spec config suggest --apply` writes each suggestion's evidence as a `#`
comment directly above the applied key, so the config explains where every
suggested command came from instead of only recording that it was suggested.

## Motivation

Today an applied block carries only `# suggested by spec config suggest`, so
reading the config later can't show why `pnpm build` or `make test` was
chosen without re-running discovery. Since FEAT-091 guarantees every applied
suggestion carries a verified citation, that citation is worth persisting —
it is accurate, checkable, and cheap to write.

## Requirements

Addresses: REQ-020

## Design

- Under the existing `# suggested by spec config suggest` header, each
  appended key is preceded by `# <reason>` — the same evidence shown in the
  review output (comma-separated citations, e.g. `package.json: scripts.build,
  .github/workflows/ci.yml`). Comments never change config meaning.
- Reasons are single-line already (agent lines are split on `\n` before
  parsing), but sanitize anyway: collapse all whitespace runs to single
  spaces so a crafted reason cannot inject config lines or extra comments.
- Suggestions with an empty reason get no comment line — possible only for
  hand-forged cache entries, since agent and detection suggestions always
  carry evidence.
- Attribution is per key: evidence from different sources stays on the
  citation it produced, agent- and detection-origin suggestions look
  identical (both are verified citations — provenance beyond that is noise).
- Existing behavior is unchanged elsewhere: only unset keys are appended,
  re-runs cannot duplicate evidence (a configured key is never rewritten),
  and the comment describes the suggestion as written — if the user edits
  the command later, the `# suggested by spec config suggest` header still
  marks the whole block as machine-suggested rather than hand-authored.

## Acceptance Criteria

- [x] `--apply` writes `# <reason>` above each appended key under the
      suggested-by header; multi-citation reasons keep their order.
- [x] A reason containing newlines/tabs is collapsed to one comment line and
      cannot inject config or extra comments.
- [x] Suggestions without a reason append bare `key: value` lines.
- [x] Re-applies and partial applies never duplicate or misattribute
      comments; already-configured keys are untouched.
- [x] FEAT-051 documents evidence-preserving apply.
