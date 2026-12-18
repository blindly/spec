---
covers: [internal/config/config.go, internal/cmdconfig/configcmd.go, internal/cmdcheck/check.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/agent/catalog.go, internal/agent/output.go, internal/agent/run.go, internal/repo/agent.go, internal/cmdconfig/spec_test.go, internal/repo/facts_test.go, README.md, internal/cmddoc/help.go]
created: 2026-12-06
depends_on: [FEAT-072, FEAT-075]
id: FEAT-076
status: implemented
title: structured agent config writing and validation
type: feature
---

# structured agent config writing and validation

## Summary

Add a narrow, comment-preserving structured writer for agent model/effort
settings and use Freehand's local model catalog to warn about likely model
typos during `spec check`. The writer is exposed through an explicit
user-directed `spec config set` operation; `spec config suggest --apply`
continues not to choose model policy automatically.

## Motivation

FEAT-072 made structured model/effort configuration possible, but users
must hand-edit nested blocks. FEAT-075 can list local models but cannot use
that evidence to catch mistakes. These two gaps are closely related: once
model names are easy to write, typo feedback becomes more important.

A general YAML writer remains out of scope. The useful narrow slice is
scalar `model` and `effort` leaves under `agents.base`, `agents.design`,
and `agents.implementation`. Those fields have no legacy flat equivalent,
so writing them cannot conflict with flat keys.

## Requirements

Addresses: REQ-004

- Add `spec config set <canonical-path> <value> [global|repo]` for
  `agents.<base|design|implementation>.<model|effort>` only.
- Default to repository config inside a spec repository; require an
  explicit `global` target for user-level configuration. Outside a spec
  repository, `global` must be explicit.
- Preserve the existing file as a line-oriented document: do not parse and
  re-emit YAML, do not drop unrelated comments or ordering, and make the
  smallest line edit possible.
- If no `agents:` block exists, append one. If the group exists, update or
  insert only the target leaf. Refuse to write malformed structured config
  rather than compounding the error.
- Model and effort values must be simple nonempty scalars or `null`/`~`
  for reset semantics; reject whitespace and comment-significant input
  rather than adding quoting complexity.
- During `spec check`, compare effective named-harness model settings
  against verified local adapter catalogs when available. A missing model
  is a warning, not a failure, because catalogs can be stale or account-
  specific. Catalog discovery failure is also a warning at most.
- Do not validate opaque model names for adapters without a verified
  local catalog command, including Claude (FEAT-080). Do not perform
  network synchronization or query the Devin account catalog during checks
  (FEAT-079).
- Update FEAT-072/FEAT-075 living descriptions and user documentation.

## Design

### Structured writer

Implement a narrow line editor over the fixed structured subset. It first
parses the target file; any structured parse issue rejects the write. The
writer then:

1. locates the top-level `agents:` block, or appends one when absent;
2. locates the target group using indentation-aware lines, or inserts it
   at the end of the block using the existing group indentation style;
3. replaces an existing target leaf while preserving indentation and any
   trailing ` # comment`; or inserts the leaf after the group's existing
   leaves using their indentation style.

Only `model` and `effort` are supported. `null` and `~` write reset
sentinels. Other scalar values must match a conservative token shape
(alphanumerics plus `.`, `_`, `-`, `/`) so the writer never needs quoting
or shell-like escaping. This is intentional scope control.

### CLI surface

Examples:

```bash
spec config set agents.implementation.model gpt-6.2-sol
spec config set agents.design.effort medium
spec config set agents.base.model gpt-6-luna global
```

The command prints the file and path it changed. It does not launch an
agent or run validation commands. Like other writes, users remain
responsible for reviewing repository diffs.

### Model catalog warnings

`spec check` resolves effective base/design/implementation settings. For
named harnesses with a verified local catalog command (Freehand), it
discovers the catalog once per harness and warns when an effective model
is absent:

```text
WARN  agents.implementation.model: "bad-model" not in local freehand catalog
```

Warnings do not increment the check failure count. Missing executables,
catalog command failures, and timeouts are warnings only when a model
otherwise needs validation; they must not make unrelated checks fail.
Effort remains opaque in this feature. Devin’s catalog is API-backed, so
only `spec config suggest` queries it; `spec check` neither calls Devin
nor warns about unknown Devin model names. Claude has no catalog command;
`spec check` neither validates Claude model names nor warns about the absence
of a catalog.

## Acceptance Criteria

- [x] `spec config set` writes model/effort leaves into an absent
  `agents:` block, an existing block missing the group, and an existing
  group missing the leaf.
- [x] Rewriting an existing leaf preserves indentation, unrelated lines,
  comments, and any trailing comment on that leaf.
- [x] Malformed structured config causes the write to fail closed without
  modifying the file.
- [x] Unsupported paths, unsupported fields, empty values, whitespace-
  containing values, and non-token values produce usage/validation errors.
- [x] `null` and `~` write reset values.
- [x] Repo is the default target inside a spec repository; global writes
  work only with the explicit `global` target.
- [x] `spec check` warns, but does not fail, when a configured Freehand
  model is absent from the local catalog.
- [x] Catalog discovery failure does not fail `spec check` and does not
  perform network synchronization.
- [x] Tests cover writer insertion/replacement/comment preservation,
  malformed-config refusal, target selection, catalog warnings, and
  discovery failure.
- [x] README/help, FEAT-072, and FEAT-075 are updated in the same change.

## Deferred / known edges

- Writing harness, cmd, env, timeout, lists, or arbitrary scalars.
- General YAML writing, flow/block sequence handling, anchors, multiline
  scalars, or machine migration.
- Automatic application of model/effort suggestions and user preference
  profiles.
- Codex catalog validation and effort vocabulary validation.
