---
created: 2026-12-04
id: IDEA-007
status: refined
suggested_reason: This adds a user-facing CLI command with testable selection, explanation, and read-only behavior.
suggested_type: feature
title: spec next command
type: idea
---

# spec next command

## Notes

When you return to a repo, figuring out where to pick up can mean checking Git, the roadmap, drift, reminders, and the inbox. `spec next` should give you one concrete next step and explain why it surfaced. Readiness, lifecycle state, and due dates can guide attention. Importance, urgency, and effort are still the user's call.

Start with this order:

1. **Fix repository blockers.** Surface validation failures and other cheap checks that show the repo's spec state can't be trusted. These can outrank a dirty worktree because fixing them may be part of finishing the current change.
2. **Finish the current change.** If the worktree is dirty, recommend reviewing it with `git status --short` before verifying and committing as appropriate. A dirty tree alone doesn't tell us which spec the edits belong to.
3. **Review spec drift.** On a clean tree, surface drift before starting fresh work. Recommend inspecting the affected spec so the user can update it or mark it verified if it still describes the code.
4. **Pick up ready work.** Use the first accepted, dependency-ready item in the existing roadmap order.
5. **Triage loose ends.** Surface due reminders, then placeholders, then refined ideas that the roadmap says are ready to promote. Show stale global skill installs as a separate environment advisory.

Default to one recommendation with a short reason, the signals inspected, and the exact command to run. `spec next --all` can show the top candidate in each lane: implementation, maintenance, and triage. Mark candidates that should wait behind a blocker or unfinished change. Reuse existing ordering where available and use stable IDs for otherwise equal candidates. If nothing qualifies, say so.

Keep v1 deterministic, read-only, and cheap enough to run whenever you open a terminal. Reuse existing roadmap and dependency logic, select from structured state, and keep spec prose out of ranking. Skip agents, `verify:`, tests, and any checks that run hooks or write files. Print the command without running it. Any future `--apply` would need explicit confirmation.

Before implementation, pin down which cheap check failures qualify as repository blockers, whether any due reminder should interrupt ready work, and whether untracked files alone should trigger the dirty-worktree recommendation. Keep precedence fixed in v1 so the same repository state and reminder date yield the same result.
