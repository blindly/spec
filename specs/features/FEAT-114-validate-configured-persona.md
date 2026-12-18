---
covers: [internal/repo/persona.go, internal/repo/persona_meta.go, internal/repo/persona_test.go, persona_test.go, internal/agent/prompt.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmdcheck/check.go, internal/cmdconfig/describe.go, internal/repoinfo/detect.go, internal/cmddoc/help.go, README.md]
created: 2026-12-14
id: FEAT-114
status: implemented
title: Validate configured persona
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Validate configured persona

## Summary

A repo can select a shared development persona with `persona:` in
`.spec/config.yml`. Today that selection is resolved silently: if the named
persona file does not exist, `roleFor` returns no role and every agent prompt
runs without the persona block, with no diagnostic. `spec check` also never
looks at the configured persona, and `spec config suggest` builds its prompt
without the role or repository context at all. This feature makes persona
selection validated and visible: a missing persona fails `spec check`, an
optional `applies_to:` tag warns when the persona's declared stack does not
match the repo, and `spec config suggest` carries the same role context as
every other agent prompt.

## Motivation

The role is the instruction that tells a configured agent who it is and how it
develops here. When it is wrong or absent, the agent still works — just not in
the intended persona — and nothing surfaces that. In a real case a repo was set
to a persona (`dap-developer`) that was later deleted; `spec check` passed and
every prompt ran role-less. That is the worst failure mode: a silent no-op on a
setting the user believes is active.

Two guards close the gap without making the deterministic gate non-
deterministic:

1. **Presence is a hard error.** A configured persona that cannot be loaded is a
   configuration error, exactly like a malformed `verify:` block. `spec check`
   should fail with the persona name and the path it expected.
2. **Applicability is a warning.** A persona may declare which stacks it is for
   (`applies_to: [go]`). When `spec describe` detects a stack and none of the
   persona's tags match, `spec check` warns that the role may be a poor fit. It
   warns rather than fails because tags are a coarse proxy and detection is
   imperfect.

Semantic judgment ("does this persona fit *this task*") is deliberately out of
scope for `spec check`: it needs an agent and is not deterministic. That belongs
in an advisory command, tracked separately.

## Requirements

Addresses: REQ-041

- Requirement (a): When `persona:` is set and the persona file is missing or
  unreadable, `spec check` MUST fail with an actionable error naming the
  persona and the expected `~/.config/spec/personas/<name>.md` path. It must not
  silently resolve to no role.
- Requirement (b): A persona file MAY declare `applies_to:` as a list of stack
  tags (frontmatter or a `tags:`/`applies_to:` header line). When the repo's
  detected stack is known and none of the persona's tags match, `spec check`
  MUST warn that the persona may not fit; it MUST NOT fail.
- Requirement (c): `applies_to:` is optional. A persona without tags, or a repo
  whose stack cannot be detected, produces no mismatch warning.
- Requirement (d): `spec config suggest` MUST include the same development-role
  context (`repoContext`) that `apply`/`draft`/`refine` include, so suggestion
  prompts carry the persona.
- Requirement (e): The existing precedence is preserved — `.spec/role.md` wins
  over `persona:`, and a repo with neither has no role block and no diagnostics.

## Design

### Persona metadata

Personas are markdown files. They gain optional metadata at the top, either as
YAML frontmatter or as leading `key: value` lines:

```markdown
---
applies_to: [go]
---

# Go Developer
...
```

`parsePersonaMeta(name, body)` returns the declared tags. Only `applies_to` (and
the alias `tags`) is read; unknown keys are ignored so existing personas keep
working unchanged. The metadata is stripped from the body before it is injected
into prompts (so the agent doesn't see raw frontmatter).

### Stack tags

`repoStackTags(root)` reuses the existing detection in `describe.go`
(`detectManifests`, `jsFrameworks`, content detection) and returns a lower-case
tag set: `go`, `js`, `node`, `python`, `orbit`, `html`, `astro`, `next`, `vite`,
`svelte`, `sveltekit`, `react`, `vue`, `angular`, `pnpm`/`npm`/`yarn`/`bun`, and
so on. It is best-effort; an empty set disables applicability checks.

### Validation in spec check

In `cmdCheckScoped` (repo scope), call `checkPersona(checkCfg, st.Root, out)`:

- If `cfg.Persona` is empty or `none`, or `.spec/role.md` exists (which wins),
  do nothing.
- Load the persona. Missing/unreadable → `FAIL` (increments `problems`, so
  `spec check` exits nonzero) with the expected path.
- Else parse `applies_to`. If present and `repoStackTags` is non-empty and the
  sets are disjoint → `WARN` naming the tags and the detected stack.

`spec status` already prints the resolved `Role:` line; when the persona is
missing it currently prints nothing. `roleFor` stays the single resolver, but
`persona.go` gains a `personaMissing(name)` helper so `status` can say
`Role: persona "x" (MISSING — ...)` instead of omitting the line.

### Suggest carries the role

`cmdConfigSuggest` builds `suggestPrompt` as a constant and runs it directly.
Change the agent branch to run `suggestPrompt + "\n" + repoContext(st, 50)`,
matching the other agent prompts, so the persona (and facts/requirements) reach
the suggestion agent. The cache still stores parsed suggestions; the role text
is not part of the cache key, consistent with other prompts.

## Acceptance Criteria

- [x] With `persona:` naming a missing persona, `spec check` fails and the
      message names the persona and `~/.config/spec/personas/<name>.md`.
- [x] With a valid persona whose `applies_to` excludes the repo's detected
      stack, `spec check` warns (and still exits zero when nothing else fails).
- [x] With a valid persona and a matching (or absent) `applies_to`, `spec check`
      emits neither the failure nor the mismatch warning.
- [x] `.spec/role.md` present suppresses persona validation (it wins).
- [x] `spec status` shows a MISSING persona instead of silently omitting the
      role line.
- [x] `spec config suggest` runs the agent with the development-role/repo
      context appended; a test asserts the persona text reaches the prompt.
- [x] Metadata parsing is covered: frontmatter and header-line forms, no tags,
      and unknown keys ignored.
