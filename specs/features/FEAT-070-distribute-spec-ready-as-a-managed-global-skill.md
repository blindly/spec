---
covers: [internal/repo/templates.go, skills/payload.go, internal/cmdskill/skill.go, internal/cmdskill/skilldiff.go, internal/cmdskill/skill_integration_test.go, internal/cmdskill/skill_test.go, internal/cmdskill/spec_test.go, internal/cmdspec/preapply.go, internal/cmdspec/preapply_test.go, internal/cmdskill/init.go, internal/cmdspec/apply.go, internal/cmdspec/accept.go, internal/config/config.go, internal/cmdupdate/update.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, skills/spec-ready/SKILL.md, skills/spec-ready/pre-invoke.py, .spec/config.yml, internal/skills/diff.go, internal/skills/files.go, internal/skills/inspect.go, internal/skills/install.go, internal/skills/source.go, internal/skills/resolve.go, internal/skills/tracked.go, internal/skills/registry.go]
created: 2026-12-05
depends_on: [FEAT-052, FEAT-065]
id: FEAT-070
status: implemented
title: Distribute spec-ready as a managed global skill
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Distribute spec-ready as a managed global skill

## Summary

`spec-ready` becomes a managed operational skill distributed with the spec
binary in the same way as the `spec` skill: embedded as the bootstrap/update
payload, materialized in the global skill library, implicitly enabled at
user level, and installed only into user-level agent skill directories.
Repositories can use its pre-apply or pre-accept hook without copying the
skill into `.spec/skills/` or opting it into `skills:`.

## Motivation

The readiness gate currently exists only as a repo-owned skill in this
repository. Other repositories that want the same deterministic pre-apply
check would need to copy it, creating drift and making fixes hard to
propagate. The hook is operational tooling maintained by spec itself, just
like the spec workflow skill, so spec should distribute and update one
managed copy.

## Requirements

Addresses: REQ-016, REQ-017

- Treat `spec`, `spec-ready`, `patterns`, and `red-team` as managed operational skills
  with physical source copies in the global skill library and embedded bootstrap/update
  payloads in the binary.
- Preserve the existing `spec` skill behavior while generalizing the
  distribution machinery to multiple managed skills and multi-file skill
  payloads.
- Make `spec-ready` implicitly enabled at user level, installed only into
  user-level agent skill directories, and resolvable by `pre_apply_skills`
  or `pre_accept_skills` without a repository `skills:` entry.
- Preserve explicit repo forks: `.spec/skills/spec-ready` shadows the global
  copy at repo scope and follows normal repo-owned skill rules.
- Keep hook execution opt-in: distributing `spec-ready` makes the skill
  visible and resolvable, but the hook runs only when a repository configures
  `pre_apply_skills: [spec-ready]`, `pre_accept_skills: [spec-ready]`, or a
  list containing it.

## Design

Embed complete skill directory payloads for `spec`, `spec-ready`,
`patterns`, and `red-team` in the binary rather than embedding only
`skills/spec/SKILL.md`. Global sync seeds
missing library sources and updates verified older sources with the complete
embedded payload, including removing payload files absent upstream. It
preserves unverified or newer content (FEAT-077).
Update propagation continues to run global sync through the new binary.

Generalize the managed-global skill rules currently specific to `spec` so
they apply to every managed operational name. At repo scope, resolution is repo fork → physical
library copy → embedded fallback. Global resolution is physical library copy
→ embedded fallback. Repo sync does not install the default global copies
into repository agent skill targets and removes obsolete installs only
when ownership can be established (FEAT-077). Global sync installs managed operational skills into
user-level agent skill targets, normally as symlinks to their library copies.

Managed operational skills cannot be detached through ordinary library enablement commands.
Compatible global sync records an explicit global `skills:` entry to protect
active installs from older pruning (FEAT-077). Repo `skills:` entries for
managed operational skills are inert; they do not alter install scope.
`spec skill library` and status output identify these skills as globally enabled.
`red-team` uses this same distribution machinery and adds a separate, opt-in
pre-accept design review gate (FEAT-126).

The gate itself remains deterministic and read-only. For each apply or accept
target it requires a live, unarchived spec with no unresolved template placeholder
lines. Feature targets need checkbox acceptance criteria and a nonempty
`covers:` declaration; task targets need Spec Impact content. Authors can
add expected feature paths by hand or through `spec refine` (FEAT-078).
When those target checks pass, the hook runs `spec validate`, preferring an
executable `spec` at the repository root and otherwise using PATH. It creates
or modifies no files, and its Python hook is installed executable so it can
be invoked directly as well as through a Python interpreter.

The product source of the hook moves from this repository's
`.spec/skills/spec-ready/` to `skills/spec-ready/`. This repository removes
the repo-owned duplicate so its configured `pre_apply_skills: [spec-ready]`
resolves the managed global copy. If the physical library copy is missing
when a pre-operation hook is needed, resolution fails clearly and tells the
user to run `spec sync --global`.

## Acceptance Criteria

- [x] Embedded payloads include every file under `skills/spec/`,
      `skills/spec-ready/`, `skills/patterns/`, and `skills/red-team/`,
      including the `spec-ready` and `red-team` `pre-invoke.py` hooks.
- [x] Global sync seeds missing library copies and refreshes verified older managed
      copies for managed operational skills without requiring `--force`.
- [x] `spec-ready` resolves as a library skill once seeded, appears as
      globally enabled, and installs only into user-level agent skill dirs.
- [x] Repo sync does not install the default global `spec-ready` into repo
      agent-skill targets and removes obsolete generated installs when no
      repo fork exists.
- [x] `.spec/skills/spec-ready` remains an explicit repo override and wins
      at repo scope, including for pre-operation hook resolution.
- [x] A repository with `pre_apply_skills: [spec-ready]` but no
      `skills: [spec-ready]` entry resolves and runs the managed global hook.
- [x] This repository no longer carries the duplicate repo-owned
      `.spec/skills/spec-ready`; its configuration uses the global skill.
- [x] The distributed hook preserves the readiness rules above, is
      executable in installed copies, and remains read-only.
- [x] Tests cover multi-file embedding, global seed/update, repo migration,
      repo override, user-level install scoping, and pre-operation resolution.
- [x] Documentation and the project requirement for managed operational
      skills describe `spec`, `spec-ready`, `patterns`, and `red-team`.
