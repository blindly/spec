---
created: 2026-12-09
id: IDEA-019
status: new
title: Shell-correct CI command extraction
type: idea
---

# Shell-correct CI command extraction

## Notes

CI extraction currently treats a workflow `run:` line as a candidate spec
command. That can produce invalid suggestions because spec lifecycle
commands are argv-split rather than shell-parsed. A workflow line such as
`npm ci && npm test` would carry `&&` as a literal argument, and multiline
`run: |` blocks are not represented well either.

Possible shape: make CI extraction shell-aware. Simple known commands can
remain plain argv. Compound commands should either be reduced to the
relevant lifecycle command or wrapped explicitly as `sh -c '...'`. Steps
that cannot be represented safely should be skipped or emitted with a
warning rather than applied.

The extractor should also understand workflow details that affect the
command, especially `working-directory`, environment prefixes, and
multiline run blocks.

Questions to settle:

- When is faithful `sh -c` wrapping better than extracting one command?
- How should `working-directory` be represented: `sh -c 'cd web && ...'`,
  tool-specific directory flags, or skipped?
- Which shell syntax should force wrapping versus skipping?
- Should extraction parse GitHub Actions YAML structurally instead of
  regex-matching `run:` lines?
