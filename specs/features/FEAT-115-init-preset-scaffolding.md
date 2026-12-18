---
covers: [internal/cmdconfig/preset.go, internal/cmdconfig/preset_test.go, internal/cmdconfig/init.go, internal/cmdskill/init.go, internal/repo/init.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md]
created: 2026-12-14
id: FEAT-115
status: implemented
title: init preset scaffolding
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# init preset scaffolding

## Summary

`spec config preset apply` writes configuration but not the files that
configuration references. The built-in `orbit` preset, for example, sets
`deploy: [scripts/deploy.sh]`, yet nothing creates that shim, so a fresh repo
applies the preset and then fails to deploy. `spec init --preset <name>` closes
that gap: it initializes the repo, applies the preset's config keys, installs
the preset's skills, and scaffolds any files the preset names. Config-only
application stays available and unchanged through `spec config preset apply`.

## Motivation

`spec init` is the one-shot bootstrap for a repo; `spec deploy` runs the
resulting pipeline and is the wrong place to create files. Users applying
`spec config preset apply orbit` reasonably expect to get a working setup, but
the deploy entry points at a missing shim. Scaffolding belongs at init time,
where every other generated file (`.spec/`, `AGENTS.md`, skill installs) is
already created, and where the preset's `skills:` can be installed in the same
pass.

## Requirements

Addresses: REQ-042

- Requirement (a): `spec init --preset <name>` initializes the repository
  exactly as `spec init` does, then applies the named preset's config keys
  using the same merge, risk-gating, and package-manager normalization rules as
  `spec config preset apply`, and installs the preset's `skills:` before the
  repo skill sync.
- Requirement (b): A preset MAY declare scaffold files. Scaffolds are written
  only where the file is missing; an existing file is left untouched unless
  `--force`. Executable scaffolds are created with mode `0755`.
- Requirement (c): `spec init --preset <name>` accepts `--include-risky` and
  `--force`, mirroring `spec config preset apply`. Risky keys (`deploy`,
  `clean`, `release`, agent keys) are skipped without `--include-risky` and
  the output says how to include them.
- Requirement (d): `spec config preset apply` remains config-only: it never
  creates scaffold files, and when a preset declares scaffolds it prints a
  hint to run `spec init --preset <name>`. Plain `spec init` is unchanged.
- Requirement (e): A preset MAY declare fact hints — commented fact names and
  example values written into `.spec/facts.yml` only when the file has no
  uncommented entry for that key. Hints never overwrite existing facts.
- Requirement (f): Built-in presets include `orbit` (static single-file app)
  and `orbit-vite` (Vite build output in `dist/`), each scaffolding the
  `scripts/deploy.sh` shim and naming the `orbit_dest`, `orbit_sources`, and
  `orbit_stamp` facts.
- Requirement (g): Repo and global preset files remain flat config fragments
  and gain no scaffold support; scaffolding is a built-in-preset capability.
- Requirement (h): `spec init --preset` with no name (as the last argument)
  prints the preset list, as `spec config preset list` does, and exits
  without initializing; it works outside a repository, listing at least
  built-in and global presets. `--preset` followed by another flag still
  requires a name.

## Design

### Preset scaffold fields

Built-in presets gain two optional fields:

```go
type preset struct {
    // ...
    Scaffolds  []scaffold
    FactHints  []factHint
}

type scaffold struct {
    Path     string // relative to repo root
    Body     string
    Executable bool
}
```

Repo and global YAML presets parse as before; only built-ins populate these
fields. This keeps the preset file format flat and reviewable.

### `spec init --preset`

`cmdInit` is split into layout, agent-pointer, and skill-sync phases so the
preset can be applied after `.spec/config.yml` exists but before skills are
installed. `main.go` routes `init` through `cmdInitArgs`, which parses
`--preset`, `--include-risky`, and `--force`; the no-flag path is byte-for-byte
the old behavior. A bare `--preset` (no name) prints the preset list — repo
presets only when a `.spec/` exists — and returns without initializing.

Output names what happened, e.g.:

```
Applied 3 key(s) from preset orbit to .spec/config.yml: skills, verify, deploy
created scripts/deploy.sh
Added fact hints to .spec/facts.yml: orbit_dest, orbit_sources, orbit_stamp
Initialized spec repository.
```

### `orbit-vite`

Vite apps build to `dist/` and often inline to a single HTML file. The preset
sets `build: [npm run build]`, `verify: [npm test, npm run build]`,
`deploy: [scripts/deploy.sh]`, and `skills: [orbit-html-apps]`. Its fact hint
suggests `orbit_sources: ["dist"]` (or the inlined HTML) and
`orbit_dest: "Games/My App"`.

## Acceptance Criteria

- [x] `spec init --preset orbit --include-risky` in an empty directory creates
      `.spec/`, applies `skills`, `verify`, and `deploy`, installs the orbit
      skill, and writes an executable `scripts/deploy.sh`.
- [x] Re-running it leaves the existing `scripts/deploy.sh` untouched;
      `--force` replaces it.
- [x] Without `--include-risky`, `deploy` is skipped with an actionable
      message and no shim is written (the preset's only scaffold belongs to a
      skipped key).
- [x] `spec config preset apply orbit --include-risky` writes config only,
      creates no files, and prints the `spec init --preset` hint.
- [x] `spec init --preset orbit` appends fact hints only for keys without an
      uncommented value in `.spec/facts.yml`.
- [x] `spec init` with no flags behaves as before.
- [x] `orbit-vite` applies and scaffolds the same shim with Vite-appropriate
      build/verify settings.
- [x] The built-in preset set includes a `python` (uv) preset alongside the
      orbit, astro, and go presets.
- [x] `spec init --preset` with no name lists presets and exits without
      initializing, including outside a repository.
