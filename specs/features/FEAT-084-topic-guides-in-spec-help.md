---
covers: [internal/cmddoc/help_topics.go, help_topics_test.go, main.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go]
created: 2026-12-07
id: FEAT-084
status: implemented
title: Topic guides in spec help
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Topic guides in spec help

## Summary

`spec help` and `spec help <cmd>` cover command syntax but never explain the concepts and workflows behind major subsystems. Users discovering `.spec/hooks`, managed skills, facts, or verify/build pipelines have to read source or AGENTS.md templates. Add topic guides: `spec help <topic>` (e.g. `spec help hooks`, `spec help skills`) prints a concise how-to guide when the argument is not a command name.: One-paragraph summary.

## Motivation

Concrete instance: a repo's hand-written pre-push hook showed as "unmanaged" and the user could not discover the repo-owned `.spec/hooks/<name>` override mechanism without reading spec's Go source. The mechanism is documented only in generated AGENTS.md blocks. Help output is the natural discovery surface and currently sends users nowhere.

## Requirements

Addresses: REQ-018 — extends in-band self-explanation from command syntax to subsystem concepts

## Design

- `cmdHelp` resolution order: exact command match first (unchanged), then topic match, then the existing unknown-command error listing available topics alongside commands.
- Topics live in help.go (or a help_topics.go) as a `topicDocs` registry mirroring `commandDocs` — name plus markdown-ish text block. Plain text, no dependencies, testable by golden output.
- Initial topics: `hooks` (built-in hooks, `.spec/hooks/<name>` repo overrides replacing built-ins wholesale, delegating to `spec hook pre-push`/`spec precheck` to keep built-in behavior, sync-snapshot activation semantics, SPEC_SKIP bypasses) and `skills` (managed skill installs, repo skills, sync lifecycle). Both are the subsystems users must configure by hand today.
- `spec help` main output gains a one-line pointer to topics (e.g. `spec help <topic> — guides: hooks, skills`) so the feature is discoverable.
- Guides are concise references, not tutorials: mechanism, file locations, one minimal example, pointer to the relevant commands.

## Acceptance Criteria

- [x] `spec help hooks` prints a guide covering `.spec/hooks` overrides, delegation, and sync-snapshot activation; `spec help skills` prints the skills guide.
- [x] `spec help <cmd>` for existing commands is unchanged; unknown arguments produce an error mentioning available topics.
- [x] Main `spec help` output advertises the topic guides.
- [x] Tests cover command/topic resolution order and golden output stability.
