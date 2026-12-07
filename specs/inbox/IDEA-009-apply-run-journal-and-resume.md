---
created: 2026-12-05
id: IDEA-009
status: refined
suggested_reason: A durable apply journal and any eventual resume behavior are user-visible capabilities with outcomes that can be checked.
suggested_type: feature
title: Apply run journal and resume
type: idea
---

# Apply run journal and resume

## Notes

Apply runs can time out, fail verification, or leave partial diffs. Today, figuring out what happened depends on terminal output and the current git state, which may no longer tell the whole story.

Keep a gitignored, structured record of each run: target IDs, agent and model, prompt hash, start and finish times, worktree path when used, changed files, verification outcome, and final disposition. The goal is a durable local history for debugging and postmortems, potentially surfaced in `spec ps` and eventually used to help resume interrupted work.

Open questions: What format and retention policy make sense? Should prompts ever be stored, or only hashed, and how should paths and other sensitive information be protected? How can abandoned runs be distinguished from runs still active elsewhere? What could resume safely reconstruct, and how should it handle changed specs, configuration, or worktree state without overwriting work? Resume could be a later step rather than part of the first journal.
