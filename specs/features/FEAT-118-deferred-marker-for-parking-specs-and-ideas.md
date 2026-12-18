---
covers: [internal/spec/spec.go, internal/cmdspec/accept.go, internal/cmdspec/apply.go, internal/cmdspec/archive.go, internal/cmdreport/roadmap.go, internal/cmdcheck/dependency.go, internal/cmdreport/status.go, internal/cmdreport/advise.go, internal/cmdspec/inbox.go, internal/repo/metadata.go, internal/cmdspec/inbox_triage.go, internal/cmdreport/roadmap_json.go, internal/cmdreport/status_json.go, internal/cmdreport/ps_json.go, internal/cmdspec/inbox_json.go, internal/cmdweb/web.go, internal/cli/ps.go, internal/cmdspec/defer.go, defer_test.go, internal/cmdweb/defer_test.go, internal/cmdspec/refine_idea_test.go, refine_idea_test.go, internal/cmddoc/help.go, README.md, internal/cmdhelp/completion.go, internal/cmdcheck/crossrepo.go, internal/cmdcheck/crossrepo_test.go, internal/cmdreport/crossrepo_test.go, main.go, skills/spec/SKILL.md]
created: 2026-12-18
id: FEAT-118
status: implemented
title: Deferred marker for parking specs and ideas
type: feature
verified: 92ae59b0c7f259c41ebf8df0be4fe3a32d5425cd
---

# Deferred marker for parking specs and ideas

## Summary

There is no way to say "not now" about a spec or idea. Lifecycle status is
ordered and single-valued (draft → proposed → accepted → implemented), so
every non-done spec is treated as forward work: `spec roadmap` lists it as
ready or blocked and `spec advise` keeps recommending `spec apply`/`spec
accept` on it. The only ways to silence that are wrong semantics — rejected
or deprecated mean "won't do" and feed archive's no-longer-valid bucket —
or leaving the spec a draft, which erases the difference between "not yet
ready" and "deliberately parked". This feature adds a `deferred: true`
frontmatter marker, orthogonal to status, that removes an entry from
readiness and triage surfaces while preserving its lifecycle position and
keeping it visibly grouped rather than hidden.

## Motivation

Deferral is a state, not a stage. Encoding it as a status value conflates
two axes: if FEAT-074 is `accepted` and gets parked, a `deferred` status
erases the accepted bit, and un-parking has no defined target to return
to. A marker composes — accepted + deferred, proposed + deferred, refined
idea + deferred — and un-parking is lossless. It also avoids ambiguity in
status-sorted machinery (`sortRoadmapEntries`, `done_statuses`, archive,
lint) that would each need a carve-out for a pseudo-stage.

The motivating failure is advisory noise: a deliberately parked spec still
surfaces as the next recommended action because readiness only checks
`depends_on` and status. For inbox ideas the marker buys triage signal:
"reviewed, not now" becomes distinct from "never triaged" (the untriaged
count drops) and from "discarded" (which stays meaning "won't do", keeping
undiscard semantics clean).

## Requirements

Addresses: REQ-044

- Requirement (a): A spec or idea whose frontmatter contains `deferred:
  true` MUST be excluded from `collectOperationalRoadmap`'s ready/blocked
  sets, from `spec advise`'s ready-work and acceptable candidates, and
  from untriaged-inbox counts (`spec inbox triage`, advise's
  untriaged_inbox signal, JSON output). Exclusion MUST NOT change the
  entry's stored status.
- Requirement (b): Deferred entries MUST remain discoverable: `spec
  roadmap` renders a Deferred section and the web board groups or badges
  them, rather than hiding them like done/archived specs.
- Requirement (c): `spec defer <id>` MUST set the marker and `spec
  undefer <id>` MUST remove it, on typed specs and inbox ideas, without
  touching status. Deferring an archived spec MUST fail. Toggling MUST be
  idempotent.
- Requirement (d): A deferred spec MUST NOT satisfy `depends_on` — a
  dependent spec stays blocked exactly as it does for an unimplemented
  prerequisite.
- Requirement (e): `deferred` MUST NOT be a configured status value and
  MUST NOT count as done; `done_statuses`, archive eligibility, and
  validation MUST be unaffected.

## Design

- Storage: `deferred: true` in frontmatter meta (the generic
  `map[string][]string`); a `Spec.IsDeferred()` helper in
  `internal/spec/spec.go` reads it via `MetaGet`, treating the values
  `true`/`yes`/`1` as parked. An optional `deferred_reason:` key MAY be
  set by `spec defer <id> <reason...>` and shown in listings; it is not
  required for the marker to apply.
- Commands: new `defer.go` implements `spec defer <id> [reason...]` and
  `spec undefer <id>` via `setSpecMeta`; undefer removes both `deferred`
  and `deferred_reason`. Both resolve IDs the same way other
  single-spec commands do and refuse archived specs.
- Readiness: `activeRoadmapSpec` returns false for deferred entries. That
  check keeps deferred entries out of readiness for `spec roadmap` and
  `spec advise` via `collectOperationalRoadmap`. The same pass gathers
  deferred entries into a separate list. `spec ps` omits them from its
  in-flight queue.
- Ideas: the untriaged signal in `spec advise`, the default `spec inbox
  triage` review (including JSON), and batch inbox refinement exclude
  deferred entries. The inbox listing in text and JSON
  still shows parked ideas and identifies the marker. A deferred refined
  idea stays promotable since the marker is advisory, not a lock.
- Lifecycle flow: `spec flow` refuses a deferred spec unless `--force`
  is given. This neither changes deferral nor overrides any stage gate.
- Dependencies: local and cross-repo resolution treat the marker as
  unsatisfied even when the unchanged lifecycle status normally satisfies
  the prerequisite.
- Surfacing: `writeOperationalRoadmap` gains a "## Deferred" section;
  `web.go` groups deferred entries (badge or column) visible by default;
  `spec advise` MAY add a `deferred N` count to the signals summary.
- Docs: `help.go` command list, README, and the spec skill's status
  documentation mention the marker.

## Acceptance Criteria

- [x] `spec defer FEAT-x` sets `deferred: true`; `spec advise` no longer
  recommends apply/accept for it and `spec roadmap` lists it under
  Deferred, not Ready/Blocked; `spec undefer` restores prior behavior
  exactly.
- [x] A deferred accepted spec keeps `status: accepted` in its
  frontmatter throughout.
- [x] `spec defer IDEA-x` removes the idea from untriaged counts while
  leaving it listed in the inbox; a deferred refined idea remains
  promotable.
- [x] A spec `depends_on` a deferred spec reports blocked (not ready).
- [x] Deferred specs are visible on the web board and are not offered as
  archive candidates or counted as done.
- [x] `spec defer` on an archived or missing spec fails with a clear
  error; deferring twice and undeferring an undeferred spec are no-ops.
