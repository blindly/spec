---
covers: [internal/config/config.go, internal/maintenance/pipelines.go, internal/cmdspec/apply.go, main.go, internal/cmddoc/help.go, README.md, internal/cmdspec/spec_test.go, internal/cmdconfig/spec_test.go, internal/maintenance/args_test.go, internal/cmdspec/apply_test.go, internal/cmdgit/commit.go, internal/git/git.go, internal/cmdhelp/completion.go, internal/cmdspec/done.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdconfig/suggest_test.go, suggest_test.go, internal/cmdreview/verify_paths.go, internal/config/verify.go, internal/maintenance/verify.go, internal/maintenance/verify_integration_test.go, internal/maintenance/verify_test.go, verify_test.go, internal/config/verify_test.go]
created: 2026-12-11
id: FEAT-098
promoted_from: IDEA-007
status: implemented
title: Targeted verification
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Targeted verification

## Summary

Targeted verification gives users faster feedback for a spec or working-tree change by selecting relevant configured checks. It is an **interim check**, not a substitute for repository-wide verification as the final gate.

Plain `verify:` commands remain supported. Checks may also declare repository-relative path patterns for selection by `spec verify <id>` or `spec verify --changed`. The output identifies the mode, selected and skipped checks, and whether full verification remains necessary.

## Motivation

Running every repository check after each small change can slow iteration, especially in large repositories. Users need a predictable way to run a relevant subset without silently omitting unmapped checks or weakening the existing apply and commit gates.

## Requirements

Addresses: REQ-003 (offline operation) and REQ-018 (in-band command help).

## Design

### Configuration

Allow `verify:` to contain both existing command strings and objects:

```yaml
verify:
  - go test ./...
  - command: go test ./internal/parser/...
    paths: ["internal/parser/**"]
  - command: go test ./internal/web/...
    paths: ["internal/web/**", "web/**"]
```

- `command` uses the existing verify command parsing and execution semantics; it is not a shell expression unless existing behavior already treats it as one.
- `paths` is a nonempty flow or indented block list of repository-relative, slash-separated glob patterns. `*` matches within a path component, `**` matches zero or more components, and `?` matches one non-separator character. Patterns must not be absolute or escape the repository.
- Plain strings are **unmapped** and always run in targeted mode. This preserves existing configurations and makes targeting opt-in per check.
- Reject malformed objects, empty commands or paths, unknown object fields, and invalid patterns with a file-, line-, and key-specific diagnostic that does not echo the values (FEAT-123). Do not silently drop a check.
- Preserve existing global/repository configuration precedence and command order. Full verification runs every configured entry, regardless of mapping.

### Selection

- `spec verify` remains full verification.
- `spec verify <id>` selects using the named spec's `covers:` paths and patterns. An unknown ID is an error. If coverage is absent or empty, warn and run all checks.
- `spec verify --changed` selects from the union of staged changes relative to `HEAD`, unstaged changes, and untracked non-ignored files. Include deleted paths and both old and new names for renames. Use repository-root-relative paths and NUL-delimited Git output so unusual filenames are handled correctly. If Git cannot determine the changes, fail with an actionable error; do not report a pass.
- For a changed path, select each mapped check whose pattern matches it. For spec coverage patterns, select a check when its patterns overlap coverage; where overlap cannot be proven safely, select the check rather than risk omitting it.
- If there are no input paths, or no mapped check matches any input path, warn and run the full list. Unmapped commands alone do not count as a mapped match.
- Reject incompatible or extra arguments, including combining an ID with `--changed`.

### Execution and reporting

Run selected checks in configured order using the existing behavior: stream their output, attempt all selected checks, and return nonzero if any fails. Report the mode, selection basis, each selected and skipped check, and the reason for any full-run fallback. A targeted run must say that full verification is still needed; a fallback that actually ran all configured checks must say so. Preserve the existing message for an empty verification list and do not imply checks passed when none were configured.

`pre_commit:` and `spec precheck` are unchanged. `spec apply` continues to run the full `verify:` list unless its existing `--no-verify` option is used; `spec commit --verify` and other existing full-verification callers also remain full. No result caching is introduced: every invocation executes its selected checks.

Update command help and repository documentation with the syntax, selection and fallback rules, and the distinction between targeted feedback and the full gate.

## Acceptance Criteria

- [x] Existing string-only configuration runs unchanged in full mode; mixed string/object configuration runs every entry in order in full mode.
- [x] Targeting a valid spec selects matching mapped checks and all unmapped checks; missing coverage and zero mapped matches visibly fall back to the full list.
- [x] `--changed` includes staged, unstaged, deleted, renamed, and untracked non-ignored paths, including filenames with spaces or newlines; an empty change set falls back to full verification.
- [x] Glob matching handles root-level and nested paths, and spec coverage patterns cannot cause a potentially relevant mapped check to be skipped.
- [x] Invalid configuration, unknown IDs, invalid argument combinations, and Git failures produce actionable errors and a nonzero result without claiming verification passed.
- [x] Output identifies selected and skipped checks, the mode and fallback when applicable, and the need for a later full run when checks were skipped. Any executed check failure yields a nonzero result.
- [x] Apply, commit verification, and pre-commit behavior remain unchanged; tests cover both their full-check behavior and the new selection paths.
- [x] Help and documentation describe the configuration, compatibility, fallback behavior, and full-verification boundary.
