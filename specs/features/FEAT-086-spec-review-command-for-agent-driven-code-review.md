---
covers: [internal/cli/exitcode.go, internal/cmdreview/review.go, internal/cmdreview/diff.go, internal/cmdreview/review_test.go, review_test.go, internal/config/agent.go, agentconfig_test.go, internal/cmdcheck/agentconfig_test.go, internal/cmdconfig/agentconfig_test.go, internal/config/config.go, internal/cmdconfig/suggest.go, internal/repoinfo/packagejson.go, internal/cmdcheck/check.go, main.go, internal/cmdhelp/completion.go, internal/cmddoc/help.go, README.md, skills/spec/SKILL.md, skills/spec_test.go, specs/project/PROJ-001-spec.md, internal/agent/output.go]
created: 2026-12-07
id: FEAT-086
promoted_from: IDEA-015
status: implemented
title: spec review command for agent-driven code review
type: feature
verified: ce625ccf39202683370e1a440c67d27fd8ccc19f
---

# spec review command for agent-driven code review

## Summary

`spec review [ID…]` reviews working-tree changes with the configured agent,
grounding the review in what the project says the code should do: the
acceptance criteria and requirements of the specs those changes implement or
affect, plus the project's `.spec/patterns/` conventions. With no arguments,
changed files are matched against spec `covers:` declarations to infer which
specs are in play. With explicit IDs, the user chooses the review context.
Findings are advisory output, not a gate. Completed reviews are persisted
as transient markdown reports under `.spec/tmp/` so harnesses can hand the
findings to follow-up automation without capturing a large stdout stream.

## Motivation

Generic "review my diff" tooling lacks the two things spec already has:
intent (what the code is supposed to do — acceptance criteria, REQ
traceability) and convention (how this project solves recurring problems —
`.spec/patterns/`). A review that can check "is acceptance criterion 3
actually met, or does it merely look like it?" and "does this depart from
the project's established pattern for X?" is categorically more useful than
style critique.

Review is most valuable before commit, while changes are still cheap to
rework. `spec-ready` gates spec quality before apply, `spec verify` runs
deterministic checks, and `spec diff` offers offline orientation. Review
adds an adversarial judgment pass that examines the implementation against
the intent it claims to implement. Review quality also creates healthy systemic pressure:
vague acceptance criteria produce vague reviews, raising the value of refine
discipline and the spec-ready gate.

## Requirements

Addresses: REQ-028

- Review the working tree by default — staged, unstaged, and untracked
  changes — so findings arrive before commit.
- With no ID argument, infer relevant specs from the intersection of changed
  files and spec `covers:` declarations. Inference is a hint, not a promise:
  the command displays its inferred scope and makes gaps visible rather than
  implying a complete review.
- With explicit IDs, review the working-tree diff in light of those specs
  regardless of `covers:` overlap. Users can correct inference by naming
  specs themselves.
- Include active specs of any status in inference. Touching a file covered
  by an implemented spec is a regression risk worth reviewing, not only
  in-progress implementation work.
- Changed files no active spec covers are reported as uncovered, so users
  see the limits of the review's grounding.
- The review prompt includes the diff, the full text of each selected spec,
  and the `.spec/patterns/README.md` index when present, instructing the
  agent to read relevant pattern files when its environment permits.
- Add a `review` agent class following the existing design/implementation
  role pattern (`review_agent`, `review_agent_cmd`, `agents.review.model`,
  etc.), falling back to the base agent when unset. Using a different model
  than the implementer avoids grading one's own homework.
- Findings cite a severity, a file:line location, and the criterion,
  requirement, pattern, or convention each finding refers to. A review that
  cannot ground a finding in the spec or the diff should say so rather than
  invent confidence.
- A completed review writes its full report atomically beneath `.spec/tmp/`
  using a deterministic scope-based filename. The report contains the scope
  metadata and reviewer output verbatim, overwrites the prior report for the
  same scope, and is ignored as transient generated state.
- Agent-facing guidance treats the report as transient handoff state: pass
  the file to follow-up harnesses and do not delete it before the findings
  are consumed. A successful `spec commit` is the normal lifecycle boundary
  and removes pending reports automatically (FEAT-095), so agents should
  finish the harness handoff before committing. Manual deletion is only the
  fallback for review work abandoned without a commit.
- Stdout stays concise: it retains the scope summary, names the report path,
  and prints the parsed verdict rather than echoing the full findings.
- Exit status follows linter convention: 0 for a completed review with no
  findings, 1 for a completed review with findings, 2 for operational
  failure (no agent configured, agent error, not a git repository, empty
  diff, or report persistence failure). Scripts and future hooks can
  distinguish findings from failure.
- Context is bounded: binary files are noted by name without content,
  oversized diffs are truncated per-file with a visible notice rather than
  silently dropped, and the reviewer is told when truncation occurred.

## Design

### Diff source

Review shares selection and patch collection with the advisory `spec diff`
command (FEAT-096). The default compares the net working tree to `HEAD`,
including non-ignored untracked files. `--staged` compares the index to
`HEAD`; both use the empty tree before the first commit. `--base <ref>`
compares the merge base with `HEAD` and excludes local changes. An empty
diff is an operational failure for review. Binary files are named without
content. The changed-file inventory includes deleted paths and both sides
of renames for coverage matching.

Per-file truncation: files whose diff portion exceeds a generous budget are
truncated with an explicit marker; the prompt tells the reviewer which files
were truncated so findings about them are appropriately hedged.

### Spec selection

With no arguments, map each changed file to every non-deprecated,
non-rejected spec whose `covers:` entries match it (exact path, directory
prefix, or glob). The selected specs, the uncovered changed files, and the inference
method are printed before the review output so the user can see what
grounding was applied. With explicit IDs, those specs are used and no
inference occurs; mismatch between the diff and the spec's `covers:` is not
an error because implementations legitimately evolve coverage.

When inference selects nothing — no changed file is covered by any active
spec — the command fails operationally and suggests naming a spec
explicitly, rather than reviewing ungrounded.

### Agent role and invocation

Add `reviewAgent` as a third agent class. Resolution, timeout, environment
grants, structured model/effort options, and base-agent fallback all follow
the existing class machinery unchanged. No new configuration syntax is
introduced.

The invocation is one-shot: a single prompt containing instructions, the
diff, spec texts, and the patterns index. Agents with file access may read
pattern files or source context themselves; the prompt instructs them to,
but the review must not depend on it. The prompt is delivered through the
existing large-prompt stdin fallback when needed.

### Output

The reviewer is asked for findings in a simple markdown structure: severity
(high/medium/low), file:line, the grounded reference (criterion, REQ,
pattern), and a short explanation, followed by a one-line verdict. A
completed review is written atomically under `.spec/tmp/` as
`REVIEW_<sorted spec ids>.md` (filename components are sanitized and joined
with underscores). Broad scopes too long for common filename limits use a
bounded deterministic digest name derived from the same sorted ID list. The
report contains the review source, agent, selected specs, changed-file
scope, uncovered/truncated disclosures, and then the reviewer output
verbatim. Repeating a review for the same spec scope overwrites that
scope's prior report. The tmp directory carries a self-ignoring `.gitignore`
so these transient handoff files do not dirty the working tree.

`spec review` itself does not remove the report it just wrote: the artifact
must remain available for the follow-up harness. The normal cleanup boundary
is a later successful `spec commit`, which removes pending top-level
`REVIEW_*.md` reports because it commits the entire reviewed working tree
(FEAT-095). Agent-facing guidance treats manual deletion only as cleanup for
review work abandoned without a commit, so stale findings are not reused.

Spec stdout contains the scope summary, report path, and parsed verdict; it
does not echo the full findings. No machine parsing of findings is required
for the exit status: the prompt contract requires a verdict line of
`verdict: clean` or `verdict: findings`, and only that line is parsed. An
unparseable or missing verdict is treated as findings-present with a
warning, since a reviewer that cannot follow the output contract is not
evidence of clean code. Failure to create or write the report is an
operational failure.

### Non-goals for this iteration

- No automatic filing of findings as TASK entries. Interactive confirmation
  filing, in the style of `drift --review`, is a natural follow-up once the
  output format has real use.
- No hook integration. The exit-code contract makes a pre-commit or
  pre-push opt-in possible later, but a non-deterministic blocker must prove
  its signal-to-noise ratio as an advisory command before it can gate
  anything.
- No commit-range inference or implementation-commit traceability. `--base`
  covers the branch-review window; attributing historical commits to specs
  is a separate question.

`spec flow <id>` reuses the working-tree review with the named spec.
Unlike standalone `spec review`, flow skips an empty diff successfully.
Findings stop the pipeline by default. Flow's `--review-findings=severity`
policy can continue on unambiguously low-only findings, with a warning and
the findings verdict. Flow prints the report path in either case. This
policy does not change standalone review's verdict or exit status.

## Acceptance Criteria

- [x] `spec review` with a clean or empty working tree fails with exit 2 and
      a clear message.
- [x] Working-tree review includes staged, unstaged, and untracked changes;
      `--staged` and `--base <ref>` select their documented diff sources.
- [x] Inference maps changed files to covering active specs of any status,
      prints the selected specs and uncovered files, and fails operationally
      when nothing is selected.
- [x] Explicit IDs override inference and do not require `covers:` overlap.
- [x] The review agent class resolves `review_agent`/`review_agent_cmd`,
      `agents.review` structured options, per-class timeout and environment,
      and falls back to the base agent when unset.
- [x] The prompt contains the diff, selected spec texts, and the
      `.spec/patterns/README.md` index when present, and instructs the agent
      to consult relevant pattern files.
- [x] Binary files are named without content; oversized per-file diffs are
      truncated with visible markers disclosed to the reviewer.
- [x] A completed review atomically writes `.spec/tmp/REVIEW_<sorted spec
      ids>.md` (or the bounded digest form for a broad scope) with scope
      metadata and the reviewer output verbatim; repeated reviews of the same
      scope overwrite the same report.
- [x] `.spec/tmp/` is self-ignoring, so generated review reports do not
      appear as untracked working-tree changes.
- [x] Stdout names the report path and parsed verdict without echoing the
      full reviewer findings.
- [x] Report persistence failure is exit 2.
- [x] Exit status is 0 for clean, 1 for findings, 2 for operational
      failure, driven solely by the parsed verdict line; a missing or
      malformed verdict is treated as findings with a warning.
- [x] Findings are advisory: nothing in commit, push, or verify flows
      invokes review automatically.
- [x] Tests cover diff-source selection, spec inference, uncovered-file
      reporting, agent fallback, verdict parsing, truncation disclosure,
      report persistence/overwrites/git-ignore behavior, concise stdout, and
      exit codes.
- [x] README and help output document the command, its inference limits,
      persisted report behavior, and advisory nature; the spec skill also
      documents the transient report lifecycle, including automatic cleanup
      after a successful `spec commit`.
