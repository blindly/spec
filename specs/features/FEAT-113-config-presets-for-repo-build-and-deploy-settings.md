---
covers: [internal/cmdconfig/preset.go, internal/cmdconfig/preset_test.go, internal/cmdconfig/configcmd.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, internal/config/config.go, README.md]
created: 2026-12-14
id: FEAT-113
status: implemented
title: config presets for repo build and deploy settings
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# config presets for repo build and deploy settings

## Summary

Repos in the same family repeat the same `build`, `verify`, `pre_commit`,
`clean`, `deploy`, `audit`, and `skills` settings by hand. `spec config preset` applies
a named bundle of those settings in one step. Presets resolve from built-in
bundles, `.spec/presets/<name>.yml` in the repo, and
`~/.config/spec/presets/<name>.yml` globally, and are saved from a repo's
current settings with `spec config preset save`.

## Motivation

The orbit apps under `/data/wk/development/orbit-apps` illustrate the
repetition. `idle-pet` and `watchlist` each carry a near-identical
`scripts/deploy.sh` wired to the `orbit_folder` fact, plus orbit skills and a
`spec check` verify step. The Astro/Netlify repos under
`/data/wk/development/consulting` repeat `pnpm run build` and a Netlify deploy
step. Every new app starts by copying `.spec/config.yml` from a sibling and
editing it.

`spec config suggest` helps, but it is evidence-driven per repo: it cannot
encode a house convention such as "orbit deploys through `scripts/deploy.sh`"
or "Astro sites deploy to Netlify". Presets let a convention be named,
reviewed once, then applied consistently. They are deliberately dumber than
`spec config suggest`: a preset is a reviewed fragment, not an inference.

## Requirements

Addresses: REQ-040

- Requirement (a): `spec config preset list` lists available presets from
  built-in, repo (`.spec/presets/`), and global
  (`~/.config/spec/presets/`) scopes, and reports which source wins when a
  name appears in more than one scope.
- Requirement (b): `spec config preset show <name>` prints the preset's
  description, its keys and values, each key's risk class, and which scope
  supplied it; it makes no changes.
- Requirement (c): `spec config preset apply <name>` merges only the keys the
  preset names into the target config (repo by default, `--global` for the
  global file), preserving unrelated lines and comments. Keys already set are
  left untouched unless `--force`. Union keys (e.g. `skills`) merge with the
  existing list instead of replacing it.
- Requirement (d): Presets that set destructive or external keys (`clean`,
  `deploy`, `release`, `agent`, `agent_cmd`) apply those keys only with
  `--include-risky`; other keys apply without it. Applying a preset never
  executes the commands it writes, and the output calls this out.
- Requirement (e): `spec config preset save <name>` writes the repo's current
  effective values for the selected keys as a preset file
  (`--keys build,verify,...`; default workflow keys) under `.spec/presets/`,
  or under `~/.config/spec/presets/` with `--global`. It refuses to overwrite
  an existing preset unless `--force`.
- Requirement (f): The file format is a flat config fragment plus reserved
  `name` and `description` scalars. Unknown config keys are rejected with an
  error naming the key.
- Requirement (g): Applying a preset rewrites npm-family command shapes to the
  repo's pinned package manager using the existing `spec config suggest`
  normalization, so one Astro preset serves pnpm, npm, yarn, and bun repos.
- Requirement (h): Built-in presets exist for at least `orbit`, `orbit-vite`,
  `astro`, `go`, and `python` (uv), matching the conventions observed in this
  workspace.
- Requirement (i): `spec config preset apply` is config-only. Presets may also
  carry scaffold files and fact hints, but those are written only by
  `spec init --preset <name>` (FEAT-115); `apply` prints a hint pointing there
  when a preset declares scaffolds.

## Design

### Scaffolding is init's job

Built-in presets may declare scaffold files and fact hints (FEAT-115), but
`spec config preset apply` never writes them. This keeps the "configuration
only — no files are created or commands run" contract while letting
`spec init --preset` bootstrap a complete, deployable repo.

### Preset file format

A preset is a flat config fragment. `name` and `description` are reserved
metadata; every other top-level key must be a known config key:

```yaml
name: astro
description: Astro static site — build with the package manager, deploy to Netlify
build: [npm run build]
verify: [npm run build, spec validate, spec check]
deploy: [npx netlify-cli deploy --prod]
clean: [rm -rf node_modules]
```

The loader reuses `config.ParseConfigFile`/`splitConfigLine` semantics rather
than adding a YAML dependency, consistent with the rest of config parsing.
Values are written verbatim as `key: value` lines.

### Resolution and precedence

`spec config preset` resolves a name across three scopes, nearest first:

1. repo: `<root>/.spec/presets/<name>.yml`
2. global: `~/.config/spec/presets/<name>.yml` (honoring `XDG_CONFIG_HOME`)
3. built-in: an in-binary table in `preset.go`

A closer scope shadows a farther one by name. `list` shows all names once with
the winning scope, plus any shadows. `show` prints the winning preset and notes
the scope.

### Applying

`apply` computes the fragment's values, then:

- rejects unknown keys and malformed metadata;
- normalizes npm-family command lists to the repo's pinned package manager
  (`normalizePMCommands`, reused from `suggest.go`);
- splits keys into eligible and skipped-by-risk using the same
  `suggestionRisk` classification as `spec config suggest` (`clean`, `deploy`,
  `release`, `agent` are opt-in);
- reads the current raw config, so keys already present are reported and left
  alone unless `--force`; `skills` (a union key) is merged with any existing
  repo list, whether it uses flow or block syntax (FEAT-123);
- writes all resulting `key: value` lines in one atomic pass
  (`internal/config.ApplyConfigValues`), preserving unrelated lines and
  comments.

Applying configuration writes text only. It does not run `build`, `clean`,
`deploy`, or skill installation; the command prints a reminder of that.

### Saving

`save` reads the merged effective config for the named keys (via the same
value rendering `spec config suggest` uses), writes the preset, and prints the
path. A saved preset is ordinary committed config: teams can review and reuse
it. Save refuses to overwrite unless `--force`.

### Built-ins

- `orbit`: `skills: [orbit-html-apps]`, `verify: [spec check]`,
  `deploy: [scripts/deploy.sh]`. Mirrors `idle-pet`/`watchlist`; the deploy
  script is repo-owned and expects an `orbit_folder` fact, so the preset
  description says so and `deploy` is risk-gated.
- `astro`: `build: [npm run build]`,
  `verify: [npm run build, spec validate, spec check]`,
  `deploy: [npx netlify-cli deploy --prod]`. Package-manager normalization
  turns `npm` into `pnpm` in pnpm-pinned sites.
- `go`: `build: [go build ./...]`,
  `verify: [go test ./..., go vet ./...]`, `pre_commit: [go vet ./...]`,
  `clean: [go clean]`.

## Acceptance Criteria

- [x] `spec config preset list` lists built-in, repo, and global presets and
      marks the winning scope; a repo preset shadows a built-in of the same
      name.
- [x] `spec config preset show orbit` prints the description, values, risk
      classes, and source, and changes no files.
- [x] `spec config preset apply astro` in a pnpm repo writes
      `build: [pnpm run build]` and the Astro verify list, leaves unrelated
      config lines and comments intact, and does not write `deploy` without
      `--include-risky`.
- [x] `spec config preset apply orbit --include-risky` writes the deploy line;
      without the flag it reports the skipped key and the flag to include it.
- [x] Applying a preset twice (or onto already-set keys) does not duplicate or
      overwrite them; `--force` overwrites. `skills` unions rather than
      replaces.
- [x] `spec config preset save local --keys build,verify` writes
      `.spec/presets/local.yml`; a second save fails without `--force` and
      succeeds with it; `--global` writes under `~/.config/spec/presets/`.
- [x] A preset naming an unknown key returns an error naming that key.
- [x] Unit tests cover resolution precedence, risk gating, union merge,
      no-overwrite/force, save round-trip, and rejection of unknown keys.
