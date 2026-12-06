---
created: 2026-12-05
id: TASK-013
kind: bug
status: draft
title: Report direct agent edits when refine returns no body
type: task
---

# Report direct agent edits when refine returns no body

## Problem

An agent refining a typed spec can edit the file directly and return a summary
instead of the revised Markdown body. In a reported Devin run, the target file
changed but `spec refine` said “spec left unchanged.” The message described
the CLI's own write path and was presented as a claim about the file on disk.

## Plan

1. Capture the target file's contents before starting the agent. When the
   process succeeds but returns no usable Markdown body, read the file again.
2. If the contents changed, report that the file changed during the run and
   that `spec refine` did not validate the edit. This wording also covers a
   concurrent edit by another process.
3. Confirm unchanged contents before saying the file was unchanged. If the
   file was removed or cannot be read, report that separately.
4. Keep the nonzero exit status and preserve the file as it stands. A normal
   Markdown response continues through the existing atomic write path.

## Spec Impact

Update FEAT-005 to document the failure reporting when this task is
implemented. The agent output contract and successful write path stay the same.

## Acceptance Criteria

- [ ] A fake agent that edits the target and returns only a summary causes
  refinement to fail with a message that identifies the on-disk change and
  says the edit was unvalidated. The edit is preserved.
- [ ] A summary-only response with identical before-and-after contents
  still reports that the spec was left unchanged.
- [ ] A missing or unreadable target produces an accurate diagnostic
  without claiming the file is unchanged.
- [ ] A valid Markdown response still saves the body atomically and
  preserves frontmatter.

## Outcome

Pending implementation.
