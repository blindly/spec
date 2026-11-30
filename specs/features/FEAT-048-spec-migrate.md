---
covers: [migrate.go, migrate_test.go, main.go, help.go, completion.go, README.md]
id: FEAT-048
type: feature
status: implemented
depends_on: [FEAT-047]
title: spec migrate — named convention migrations
---

## Summary

`spec migrate` ports `inv migrate` (tasks.py) as a registry of named
convention migrations — the audit+fix counterpart to `spec check`'s
detection. Runs on cwd, not `.spec/` — migrations must work in repos
that aren't spec-managed yet.

## Behavior

- `spec migrate` — audits every known migration against this repo:
  `N issue(s) — …`, `clean`, or `n/a (reason)`.
- `spec migrate <name>` — applies the named migration (apply-by-default,
  matching inv). `--dry-run` previews the exact steps without touching
  anything; `--no-verify` skips the post-migration build.
- Registry: `migrations` list of `{name, summary, audit, apply}` — new
  conventions become new entries.

## Migrations

- **`pnpm`** (port of `inv migrate`): remove foreign lockfiles →
  pin `packageManager: pnpm@<ver>` → add `npx only-allow pnpm`
  preinstall → `pnpm install` → parse "Ignored build scripts" into
  `pnpm.onlyBuiltDependencies` + re-install → optional `pnpm run build`.
  Audit mirrors `_pm_issues`: pin, foreign locks, npm block, missing or
  stale lockfile (deps absent from the lockfile's importers section),
  npm-flavored node_modules.
- **`yarn-berry`** (port of `inv yarn-migrate`): yarn 1.x detected →
  corepack enable → `yarn set version berry` → `yarn install`.

## Acceptance criteria

- [x] bare `spec migrate` audits all registered migrations
- [x] `spec migrate pnpm --dry-run` prints the plan, changes nothing
- [x] package.json edits preserve unrelated fields; fix is idempotent
- [x] lockfile staleness detected from the importers section
- [x] unknown migration names error listing known ones
