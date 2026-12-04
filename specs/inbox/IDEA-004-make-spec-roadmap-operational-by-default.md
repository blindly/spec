---
created: 2026-12-03
id: IDEA-004
status: refined
suggested_reason: This changes what `spec roadmap` shows by default and gives users a way to access the full inventory.
suggested_type: feature
title: Make spec roadmap operational by default
type: idea
---

# Make spec roadmap operational by default

## Notes

`spec roadmap` mixes planned work with implemented specs and settled ADRs. That makes it harder to see what’s still in flight or needs a decision.

Make the default view forward-looking, like the board. Show draft, proposed, and accepted features and tasks, plus unresolved ADRs. Keep the full inventory available through `--all` or an existing system view if it covers the same ground.

Open questions: Should the roadmap use the board’s status rules in repos with custom statuses? If an open item depends on a completed spec, should that dependency still appear for context? Should `--all` include archived items?
