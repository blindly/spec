package skilldata

import (
	"strings"
	"testing"
)

func TestSpecSkillTeachesCommitAndReviewArtifactWorkflow(t *testing.T) {
	payload := strings.ToLower(strings.Join(strings.Fields(SpecSkillPayload()), " "))
	for _, want := range []string{
		"never mutate repository state with raw git commands: do not run `git add`, `git commit`, or `git push`",
		"`spec commit` and `spec push` are the supported mutation interfaces",
		"read-only inspection such as `git status`,",
		"`git diff`, and `git log` remains legitimate",
		"a successful `spec commit`",
		"automatically removes pending `review_*.md` reports",
		"finish the harness handoff before committing",
		"manual removal is only for review work abandoned without a commit",
	} {
		if !strings.Contains(payload, want) {
			t.Errorf("embedded spec skill missing guidance %q", want)
		}
	}
}

func TestSpecSkillTeachesDiffCorrelation(t *testing.T) {
	payload := strings.ToLower(strings.Join(strings.Fields(SpecSkillPayload()), " "))
	for _, want := range []string{
		"before `spec commit`, run `spec diff`",
		"`git status --short` for raw worktree and index status",
		"`spec diff --short` for a quick spec-aware diff for people or `spec diff --json` for automation",
		"`spec status --json` for repository and spec health",
		"its `ready`/`blocked` footer is advisory",
		"`blocked` still exits successfully",
		"use `--short` instead of, not with, `--json` or `--patch`",
		"which covering specs changed for each covered file",
		"an unrelated spec update can satisfy the broad presence signal",
		"without satisfying per-file correlation",
		"the report is advisory and `spec commit` enforces the workflow",
		"human output compacts long shared-coverage lists",
		"use `--json` when automation needs every covering or execution id",
	} {
		if !strings.Contains(payload, want) {
			t.Errorf("embedded spec skill missing diff correlation guidance %q", want)
		}
	}
}

func TestSpecSkillTeachesReminderUsage(t *testing.T) {
	payload := strings.ToLower(strings.Join(strings.Fields(SpecSkillPayload()), " "))
	for _, want := range []string{
		"recurring obligations live in `.spec/reminders.yml`",
		"committed shared state",
		"inspect them with `spec remind` or `spec remind list`",
		"entries show due, cadence, last-done date, and any linked spec",
		"new entries start due",
		"`spec remind add <title>",
		"linking the mandating spec",
		"elapsed-day cadences",
		"calendar periods",
		"mark it `spec remind done <id>`",
		"`spec remind remove <id>`",
		"reminder mutations are repo changes to include in the normal `spec commit`",
		"never ignore it",
	} {
		if !strings.Contains(payload, want) {
			t.Errorf("embedded spec skill missing reminder guidance %q", want)
		}
	}
}
