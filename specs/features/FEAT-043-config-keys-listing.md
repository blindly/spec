---
covers: [internal/config/config.go, internal/cmdconfig/configcmd.go, internal/cmddoc/help.go, internal/cmdconfig/spec_test.go]
id: FEAT-043
type: feature
status: implemented
depends_on: [FEAT-041, FEAT-042]
title: spec config keys — discoverable configuration options
verified: "2026-01-26"
---

## Summary

The set of supported config keys lived in three places that could drift:
the `loadConfig` parse switch, the `Config.String()` dump, and the
init templates. `spec config keys` lists every supported key with its
merge scope and a one-line description, driven by the configuration key
registry. For nested agent fields, the listing uses dotted report paths
rather than literal YAML keys (FEAT-072, FEAT-073).

## Design

- `configKeys` registry in config.go: `{name, scope, doc, set}`. The
  merge loop applies `set` per key from the merged map; `repoOnly` keys
  read only the repo file. `skills` (global∪repo union) and
  `skill_global_targets` (global only, parsed in skill.go), and the design
  and implementation keys are resolved outside the loop. Class keys use
  the original file layers to preserve precedence and explicit resets.
- `spec config keys` prints `key / scope / description`. Descriptions for
  dotted report paths identify the nested `agents:` input and any accepted
  legacy flat equivalent.
- `spec config` prints effective agent settings as `harness`, `cmd`, `env`,
  `timeout`, `model`, and `effort` under `agents.base`, `agents.design`,
  and `agents.implementation`. Sources identify the winning input spelling.
  Custom command contents and grant values are withheld (FEAT-068).
  Reports use the same effective values for flow and block list inputs.
  Invalid list syntax is diagnosed instead of printing an effective value
  (FEAT-123). The report also shows the effective `tui:` command next to
  `probes:` and diagnoses an empty or non-scalar effective `tui:` value
  (FEAT-124).

## Acceptance Criteria

- [x] `spec config keys` lists every supported key with scope and doc
- [x] The key registry drives flat setters and the listing; nested agent
  descriptions distinguish report labels from config input.
- [x] Repo-only keys (release, push_command, push_on_commit) are labeled
