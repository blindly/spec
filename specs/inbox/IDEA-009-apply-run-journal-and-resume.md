---
created: 2026-12-05
id: IDEA-009
status: new
title: Apply run journal and resume
type: idea
---

# Apply run journal and resume

## Notes

Agent apply runs can time out, fail verification, or leave partial diffs. Debugging currently depends on terminal output and git state rather than a durable operational record.

Record each apply run in a gitignored structured journal: target ids, agent/model, prompt hash, start/finish time, worktree path when used, changed files, verification outcome, and final disposition. This could power better `spec ps` output, postmortems, and a future `spec apply --resume`.

Open questions: journal format and retention, whether prompts are stored or only hashed, privacy of file paths/content, how to detect abandoned runs, and what resume can safely reconstruct.

