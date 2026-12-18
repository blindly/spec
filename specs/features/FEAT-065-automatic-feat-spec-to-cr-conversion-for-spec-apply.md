---
covers: [internal/cmdspec/preapply.go, internal/cmdspec/preapply_test.go, internal/cmdspec/apply.go, internal/cmdspec/worktree.go, internal/config/config.go, internal/cmdspec/apply_test.go, internal/cmdspec/spec_test.go, skills/spec_test.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, internal/git/worktree.go]
created: 2026-12-04
id: FEAT-065
promoted_from: IDEA-007
status: implemented
title: Automatic FEAT spec to CR conversion for spec apply
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Automatic FEAT spec to CR conversion for spec apply

## Summary

`spec apply` gains an opt-in pre-apply skill hook list. A repo can configure
`pre_apply_skills: [sdd-blueprint-development]`; before apply constructs or
runs agent prompts, spec resolves each named skill and runs its conventional
`pre-invoke.py` hook. The initial use case is DAP blueprint development,
where the `sdd-blueprint-development` hook converts FEAT specs that modify
existing blueprints into the CR (Change Request) format required by the SDD
process.

## Motivation

DAP blueprint repos currently require a manual preparation step before
applying specs:

```sh
cd .devin/skills/sdd-blueprint-development
python pre-invoke.py
spec apply
```

The step is easy to forget, and running it manually separates the conversion
from the apply operation that depends on it. The conversion is workflow-specific,
so spec should not hard-code DAP or CR logic; it needs a small, opt-in hook
mechanism that knows how to invoke a skill-provided preparer.

## Requirements

Addresses: REQ-023

- Hooks are opt-in through flat config syntax that spec's existing config
  parser can represent. Presence in the list is the enablement; there is no
  redundant `enabled: true` object.
- Hooks must be skill-aware: a configured skill may resolve through spec's
  repo, managed-global, or enabled-library skill machinery. Non-managed
  skills may also resolve through an installed skill directory in the repo's
  known agent skill locations.
- Hooks run before execution prompts are constructed, so prompt content
  reflects spec edits made by the hook. `--print` remains side-effect-free
  and does not run hooks.
- Hook failure prevents the agent run. A missing configured skill, missing
  `pre-invoke.py`, missing Python interpreter, non-zero exit, or timeout is
  a configured-but-broken error rather than a warning.
- Hooks must be idempotent because they run on every applicable apply
  invocation. Conversion logic itself remains owned by the skill, not spec.
- Worktree apply executes hooks in the temporary worktree context so their
  edits become part of the reviewed worktree diff rather than dirtying the
  main work tree.

## Design

### Configuration

A new flat list key is supported in repo or global config:

```yaml
pre_apply_skills: [sdd-blueprint-development]
```

The key uses a flat list of names, like the string-list syntax of
`pre_commit:`. It does not support objects like `verify:` does. As with
other non-union keys, a repo value replaces the global value. Nested hook
objects and an `enabled` flag are deliberately not introduced here; omit
a name from the effective list to disable that hook.

### Skill resolution and hook contract

For each configured skill name, resolution prefers:

1. `.spec/skills/<name>/` (repo-owned source)
2. a managed operational library skill, or an enabled library skill resolved
   by the existing `skills:` machinery
3. for non-managed skills, an installed `<name>` directory in the repo's
   configured or known agent skill dirs (`.devin/skills/`, `.claude/skills/`,
   `.agents/skills/`, and custom `skill_targets:`)

The hook entrypoint is always `<skill>/pre-invoke.py`. spec runs it with the
first available Python interpreter (`python`, then `python3`) without a shell.
The process working directory is the resolved skill directory, matching the
existing manual invocation pattern. spec provides these environment variables:

- `SPEC_REPO_ROOT` — absolute path of the work tree being applied
- `SPEC_APPLY_TARGETS` — comma-separated ids selected for this apply run
- `SPEC_SKILL_DIR` — absolute path of the resolved skill directory

Hook stdout and stderr stream through `spec apply`. The hook uses the
configured `agent_timeout`. Because the hook is explicitly configured, every
resolution or execution failure aborts before any agent starts.

### Apply integration

Hooks are invocation-scoped rather than per-target: one apply invocation runs
each configured hook once after eligibility validation and user confirmation,
but before apply prompts and drift context are constructed. The hook receives
all selected target ids in `SPEC_APPLY_TARGETS`. After successful hooks, spec
reloads the target specs and uses the refreshed content in prompts; if a hook
removes a selected target, apply fails before invoking the agent.

`spec apply --print` does not run hooks: printing remains a side-effect-free
inspection path, so its output can predate hook conversions. Worktree apply
is the exception to the main-tree execution location: hooks run after the
temporary worktree is created and before prompt construction there, so hook
edits are included in the patch imported back only when the apply succeeds.

spec does not interpret FEAT, CR, SDD, blueprint files, or conversion state.
It only provides the invocation mechanism. The skill owns detection of
relevant specs, conversion, idempotence, and validation of its own output.

## Acceptance Criteria

- [x] `pre_apply_skills: [name]` is parsed as a flat config list and shown in
      config output/templates.
- [x] A repo-owned or enabled library skill with `pre-invoke.py` runs before
      apply, receives the documented environment, and its spec edits appear
      in the agent prompt.
- [x] A manually installed skill in a known repo agent skill dir can satisfy
      the same hook without a `skills:` entry.
- [x] Missing skills, missing hook files, failing hooks, and missing Python
      abort before the configured agent runs.
- [x] Multiple targets are passed once in `SPEC_APPLY_TARGETS`; hooks are not
      run once per target.
- [x] `--print` does not run hooks or mutate the work tree.
- [x] Worktree apply runs hooks in the worktree context and imports their
      successful edits with the agent diff.
- [x] Help, README, config templates, the spec skill, and tests document the
      key and hook contract.
