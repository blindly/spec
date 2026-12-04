---
created: 2026-12-04
id: FEAT-065
promoted_from: IDEA-007
status: draft
title: Automatic FEAT spec to CR conversion for spec apply
type: feature
---

# Automatic FEAT spec to CR conversion for spec apply

## Summary

#### Problem

When using spec-driven development for DAP blueprints, FEAT specs that
modify existing blueprints need to be converted to CR (Change Request)
format to follow the SDD (Software Design Document) process. Currently this
requires manual conversion.

#### Proposed solution

Add automatic FEAT spec to CR conversion as an optional feature in
`spec apply`, specifically for repos using the `sdd-blueprint-development`
skill.

#### Implementation options

##### Option 1: Pre-apply hook (recommended)

- Add a configurable pre-apply hook that runs before `spec apply`.
- The hook would detect FEAT specs modifying existing blueprints.
- Convert them to CR format automatically.
- Configure through `.spec/config.yml`:

```yaml
pre_apply:
  - type: feat-to-cr-conversion
    skill: sdd-blueprint-development
```

##### Option 2: Integrated into `spec apply`

- Add a flag to `spec apply`: `spec apply --convert-feats`.
- When enabled, run the conversion before applying specs.
- Works with or without a skill dependency.

##### Option 3: `spec refine` integration

- When `spec refine` runs on a FEAT spec, check whether it modifies an
  existing blueprint.
- If yes, automatically convert to CR format and update the spec.
- Requires persona configuration to include conversion logic.

#### Use case

This is specifically for DAP blueprint development workflows where:

- Specs follow the SDD process.
- FEAT specs for existing blueprints must be converted to CRs.
- The `sdd-blueprint-development` skill is already configured in the repo.

#### Example workflow

Before:

```sh
# Manual conversion required
cd .devin/skills/sdd-blueprint-development
python pre-invoke.py
spec apply
```

After:

```sh
# Automatic conversion
spec apply  # Converts FEAT specs to CRs automatically
```

#### Requirements

- Optional: opt in per repo, not forced on all spec users.
- Skill-aware: check whether the `sdd-blueprint-development` skill is
  enabled.
- Idempotent: skip already-converted specs.
- Configurable: allow the repo to specify which skill to use for conversion.

#### Configuration example

```yaml
# .spec/config.yml
spec_hooks:
  pre_apply:
    - type: feat-to-cr
      skill: sdd-blueprint-development
      enabled: true
```

#### Alternative: generic hook system

More generally, add a generic pre-apply hook system that allows repos to run
custom scripts before `spec apply`:

```yaml
# .spec/config.yml
pre_apply:
  - command: .devin/skills/sdd-blueprint-development/pre-invoke.py
    enabled: true
```

This would be more flexible and reusable for other use cases beyond FEAT
conversion.

## Motivation

TODO

## Requirements

Addresses: TODO (list REQ-xxx ids this feature implements)

## Design

TODO

## Acceptance Criteria

- [ ] TODO
