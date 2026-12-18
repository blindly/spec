---
covers: [internal/cmdconfig/describe.go, internal/repoinfo/detect.go, internal/cmdconfig/describe_test.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md]
depends_on: FEAT-048
id: FEAT-049
status: implemented
title: spec describe — detected project stack
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

## Summary

`spec describe` reports what the repo *is*: manifests, package manager,
frameworks, tooling. Ports `inv status`'s project-type detection and
adds the framework layer it never had. Runs on cwd — a repo needn't be
spec-managed.

## Behavior

- **Stack** — every detected manifest (a repo can be go + js + python):
  `go.mod` → module path; `package.json` → name + `type`; `pyproject.toml`
  → project name + detected python frameworks (django/flask/fastapi/
  uvicorn); plus rust/php/java/ruby/elixir/deno manifest presence.
- **JS section** — `pm` (packageManager pin, else inferred from lockfile:
  bun/pnpm/yarn/npm), `health` (npm blocked? lockfile fresh/stale?
  node_modules flavor — reusing `readPnpmHealth`), `needs` (issues from
  `pnpmAudit` + `→ spec migrate pnpm` hint), `fw` (frameworks).
- **Frameworks** — package.json dep names ∪ config-file globs: sveltekit,
  svelte, astro, next, nuxt, remix, vite, react, vue, angular, solid,
  qwik, tailwind, playwright, vitest, biome, express, hono.
- **Stack: orbit** — `*.orbit` files are a first-class manifest (orbit
  app repos are orbit-only): `orbit  2 page(s): app.orbit, budget.orbit`.
- **Subprojects** — manifests one level deep (`ls */pyproject.toml`
  signal): each immediate subdirectory with a manifest lists its stacks
  (`api/  go: example.com/api`), catching sibling-project dirs and
  monorepo packages the root doesn't describe. Hidden and vendored dirs
  (node_modules, .git, dist, …) skipped.
- **Python section** — `pm` (uv.lock→uv, poetry.lock→poetry,
  Pipfile→pipenv, else [tool.uv]/[tool.poetry] sections, default pip),
  `venv` (.venv present), `tools` ([tool.*] sections — first dotted
  segment, known set: uv/poetry/hatch/ruff/black/mypy/pytest/…).
- **Content** — counts of manifest-less file types: `.html`, `.ipynb`,
  `.sql`, `.graphql` (walks the repo, skipping vendored dirs —
  node_modules, .git, dist, vendor, …). The stack signal for repos with
  no manifest at all (static sites, notebooks).
- **Tools** — Dockerfile/compose/Makefile/Taskfile/Procfile/hosting
  configs/github-actions/devcontainer.
- `ARCHIVED.md` first line surfaces as an `ARCHIVED:` banner.
- **VERSION** — the spec stamp `<major>.<yy>.<mm>-build-<ddhhmm>`
  translates to the timestamp it encodes:
  `VERSION: 1.26.11-build-301350 (last updated 2026-11-30 13:50)`.
  Non-conforming files print raw; absent is quiet.

## Design

- `detectManifests(dir)` returns the manifest set for one directory —
  called for the root and reused per-subdirectory by `detectSubManifests`
  (one level deep, `os.ReadDir`, skipping `.*` and `contentSkipDirs`).
- Per-ecosystem detail extracted inline: go.mod module path,
  package.json name/type, pyproject name + `pythonFrameworks`.
- `describeJS`/`describePython` run only for root manifests — subproject
  health lines would multiply output for no decision-making gain.
- `detectContent` walks the whole tree (vendored dirs skipped) — its
  counts already include subproject files.

## Rationale

Detection is descriptive, not prescriptive — it reports what's on disk
so humans and agents see the stack (and which migrations apply) without
guessing. The migrate integration is deliberate: describe surfaces the
audit, migrate fixes it.

## Acceptance criteria

- [x] multi-manifest repos report every detected ecosystem
- [x] js pm prefers the packageManager pin over lockfile inference
- [x] frameworks detected from both deps and config files
- [x] pm health + "needs → spec migrate pnpm" shown for js repos
- [x] non-spec repos work (cwd, not mustStore)
- [x] content files counted, vendored dirs skipped
- [x] `.orbit` pages appear as a Stack manifest with page names
- [x] subdirectory manifests reported as Subprojects; vendored/hidden skipped
- [x] python pm inferred from lockfiles/tool sections; [tool.*] reported
- [x] VERSION stamp translated to its timestamp
