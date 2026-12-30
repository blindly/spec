---
covers: [internal/cmdskill/skillownership.go, internal/cmdskill/skillownership_test.go, internal/cmdskill/skill.go, internal/cmdcheck/check.go, skills/spec/SKILL.md, README.md]
created: 2026-12-23
id: FEAT-128
status: draft
title: spec check warns instead of failing on managed skill version skew
type: feature
---

# spec check warns instead of failing on managed skill version skew

## Summary

`spec check` reclassifies managed-skill *version-skew* findings — cases where the running binary is older than the payloads or install records it audits — from FAIL to WARN in the default and `--repo` scopes. Genuinely ambiguous or corrupt install state (unreadable sources, ambiguous ownership) remains FAIL. Explicit install audits (`spec check --global`, `spec skill check`) and repair (`spec sync`) keep their strict behavior.

## Motivation

`spec apply`'s verify gate has failed repeatedly on environment skew unrelated to the change under review: after `spec release` bumps `VERSION` and syncs global skill payloads, a repo's `./spec` binary still embeds the previous stamp, and `spec check` — run as a `verify:` entry — fails with "newer managed skill payload; upgrade this binary" or "unrecognized operational skill." The repo change is fine; the *toolchain* is one release stale. This is the third observed occurrence.

These findings are environment advisories, not repository defects — the same category `spec check` already treats as WARN (disabled hooks, unresolved cross-repo references, stale imports). The dedicated audits (`spec check --global`, `spec skill check`) exist precisely to police install state strictly; the general check should surface skew without gating every verify on it.

## Requirements

This feature does not claim an existing project REQ. It changes severity classification of existing findings only; it must not change what `spec sync` repairs, what `spec skill check` reports, or any hook/config semantics.

## Design

- Split `reconcileGlobalSkills` findings into two classes:
  - **Skew (binary older than recorded state)**: "newer managed skill payload … upgrade this binary", "unrecognized operational skill … upgrade if newer", and source-content mismatches where the on-disk managed source differs from what the running binary embeds (today's "stale managed source; run spec sync --global" refresh case). In `spec check` default/`--repo` scope these print as WARN with the same message plus the remediation hint (`spec update`, rebuild, or `spec sync --global`).
  - **Integrity (state is wrong regardless of binary version)**: unreadable managed source, ambiguous ownership/payload version, missing build stamp, inventory corruption. These remain FAIL in every scope.
- `spec check --global` and `spec skill check` keep FAIL severity for all classes — they are the explicit install audits where skew must stay loud. `spec sync` behavior is unchanged: it repairs what it can and reports the rest.
- Implementation shape is open (e.g., `reconcileGlobalSkills` returning classified findings or a severity parameter), but the check/sync/skill-check call sites must preserve the table above.
- Document in `skills/spec/SKILL.md` and README that `spec check` treats version skew as advisory while dedicated skill audits remain strict.

## Acceptance Criteria

- [ ] With global skill payloads newer than the running binary's stamp, `spec check` and `spec check --repo` print WARN (not FAIL) and still exit successfully; `spec check --global` and `spec skill check` still FAIL.
- [ ] An install record for a skill name the binary doesn't recognize produces WARN in check scopes, FAIL in global/skill-check scopes.
- [ ] A managed source whose bytes differ from the running binary's embedded payload warns in check scopes with a `spec sync --global`/rebuild hint.
- [ ] Unreadable sources, ambiguous ownership, and corrupt inventories still FAIL in all scopes.
- [ ] `spec sync` and `spec sync --global` repair behavior is unchanged.
- [ ] Tests cover each skew class across check scopes plus the integrity classes that must stay FAIL. Existing check/sync/skill tests pass unchanged except where severity assertions are updated.
