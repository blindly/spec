package cmdreport

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func runAdvise(args ...string) (string, string, error) {
	var out, errOut bytes.Buffer
	err := CmdAdvise(&out, &errOut, args)
	return out.String(), errOut.String(), err
}

func testAdviceRefs(id string) adviceRefs {
	return makeAdviceRefs([]adviceRef{{ID: id, Title: id + " title", Type: "feature", Status: "accepted"}})
}

func TestSelectAdvicePrecedence(t *testing.T) {
	s := adviceSignals{
		Validation:     adviceCheck{OK: false, FailureCount: 1},
		RepoCheck:      adviceCheck{OK: false, FailureCount: 1},
		Git:            adviceGitSignal{Repository: true, Dirty: true, Files: 1},
		Drift:          testAdviceRefs("FEAT-010"),
		ReadyWork:      testAdviceRefs("FEAT-011"),
		Acceptable:     testAdviceRefs("FEAT-013"),
		DueReminders:   testAdviceRefs("remind-1"),
		Placeholders:   testAdviceRefs("FEAT-012"),
		RefinedIdeas:   testAdviceRefs("IDEA-001"),
		UntriagedInbox: testAdviceRefs("IDEA-002"),
	}
	baseline, lanes, _ := selectAdvice(s)
	if baseline.Kind != "validation" {
		t.Fatalf("validation should win first, got %s", baseline.Kind)
	}
	if lanes.Maintenance == nil || lanes.Maintenance.Kind != "validation" ||
		lanes.Implementation == nil || lanes.Implementation.Kind != "ready-work" ||
		lanes.Triage == nil || lanes.Triage.Kind != "placeholder" {
		t.Fatalf("wrong lane winners: %+v", lanes)
	}

	steps := []struct {
		name  string
		clear func()
		want  string
	}{
		{"repo check", func() { s.Validation.OK = true }, "repo-check"},
		{"ready work", func() { s.RepoCheck.OK = true }, "ready-work"},
		{"accept", func() { s.ReadyWork = adviceRefs{} }, "accept"},
		{"placeholder", func() { s.Acceptable = adviceRefs{} }, "placeholder"},
		{"refined idea", func() { s.Placeholders = adviceRefs{} }, "refined-idea"},
		{"inbox triage", func() { s.RefinedIdeas = adviceRefs{} }, "inbox-triage"},
		{"due reminder", func() { s.UntriagedInbox = adviceRefs{} }, "due-reminder"},
		{"drift", func() { s.DueReminders = adviceRefs{} }, "drift"},
		{"dirty", func() { s.Drift = adviceRefs{} }, "dirty-worktree"},
		{"none", func() { s.Git.Dirty = false; s.Git.Files = 0 }, "none"},
	}
	for _, step := range steps {
		step.clear()
		baseline, _, _ := selectAdvice(s)
		if baseline.Kind != step.want {
			t.Errorf("%s: got baseline %s, want %s", step.name, baseline.Kind, step.want)
		}
	}
}

func TestSelectAdviceGlobalCheckIsOnlyAdvisory(t *testing.T) {
	s := adviceSignals{
		Validation:  adviceCheck{OK: true},
		RepoCheck:   adviceCheck{OK: true},
		GlobalCheck: adviceCheck{OK: false, FailureCount: 2},
		Git:         adviceGitSignal{Repository: true},
	}
	baseline, _, env := selectAdvice(s)
	if baseline.Kind != "none" {
		t.Fatalf("global check became repository baseline: %+v", baseline)
	}
	if len(env) != 1 || env[0].Command != "spec check --global" {
		t.Fatalf("missing global environment advisory: %+v", env)
	}
}

func TestAdviseNoWorkDeterministic(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("initial")

	out, errs, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatalf("advise failed: %v\n%s", err, errs)
	}
	for _, want := range []string{"mode: deterministic", "Next: No recommended repository action", "validation ok", "git clean"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestAdviseDirtyUntrackedWins(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("initial")
	testutil.WriteFile(t, st, "scratch.txt", "untracked\n")

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Finish or review the current change") || !strings.Contains(out, "Command: git status --short") {
		t.Fatalf("dirty worktree not recommended:\n%s", out)
	}
}

func TestAdviseSpecOnlyDirtIsNotDirty(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	id := testutil.FeatureWithStatus(t, st, "ready feature", "accepted")
	commit("initial")

	// Spec-surface edits — a modified spec, a new inbox idea, and a .spec
	// file — are in-progress spec state, not a dirty worktree.
	testutil.WriteBody(t, st, id, "# ready feature\n\n## Summary\n\nrevised\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	repofixture.NewIdea(t, st, "untitled thought", nil)
	testutil.WriteFile(t, st, ".spec/notes.md", "working notes\n")

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Finish or review the current change") {
		t.Fatalf("spec-only dirt became dirty worktree:\n%s", out)
	}
	if !strings.Contains(out, "Command: spec apply "+id) {
		t.Fatalf("ready work not recommended:\n%s", out)
	}
	if !strings.Contains(out, "spec file(s) uncommitted") {
		t.Fatalf("spec edits not reported in signals:\n%s", out)
	}
}

func TestAdviseMixedDirtCountsSpecFilesSeparately(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("initial")
	testutil.WriteFile(t, st, "scratch.txt", "untracked\n")
	testutil.WriteFile(t, st, ".spec/notes.md", "working notes\n")

	out, _, err := runAdvise("--json")
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Baseline struct {
			Kind string `json:"kind"`
		} `json:"baseline"`
		Signals struct {
			Git struct {
				Dirty     bool `json:"dirty"`
				Files     int  `json:"files"`
				SpecFiles int  `json:"spec_files"`
			} `json:"git"`
		} `json:"signals"`
	}
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if decoded.Baseline.Kind != "dirty-worktree" {
		t.Fatalf("non-spec dirt should still win: %+v", decoded.Baseline)
	}
	if !decoded.Signals.Git.Dirty || decoded.Signals.Git.Files != 1 || decoded.Signals.Git.SpecFiles != 1 {
		t.Fatalf("wrong git signal: %+v", decoded.Signals.Git)
	}
}

func TestAdviseReadyWorkAndLanes(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	id := testutil.FeatureWithStatus(t, st, "ready feature", "accepted")
	commit("add ready feature")

	out, _, err := runAdvise("--no-agent", "--all")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec apply "+id) {
		t.Fatalf("ready work not recommended:\n%s", out)
	}
	for _, want := range []string{"implementation:", "maintenance:", "triage:", "Apply ready work item " + id} {
		if !strings.Contains(out, want) {
			t.Fatalf("--all output missing %q:\n%s", want, out)
		}
	}
}

func TestAdviseReadyWorkOutranksDrift(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.LiveFeature(t, st, "living feature", "code.txt")
	ready := testutil.FeatureWithStatus(t, st, "ready feature", "accepted")
	testutil.WriteFile(t, st, "code.txt", "v1\n")
	commit("initial")
	testutil.WriteFile(t, st, "code.txt", "v2\n")
	commit("change covered code")

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec apply "+ready) {
		t.Fatalf("ready work did not win over drift:\n%s", out)
	}
	if !strings.Contains(out, "drift 1") {
		t.Fatalf("drift missing from signals:\n%s", out)
	}
}

func TestAdviseDriftWinsWhenNoWork(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	drifted := testutil.LiveFeature(t, st, "living feature", "code.txt")
	testutil.WriteFile(t, st, "code.txt", "v1\n")
	commit("initial")
	testutil.WriteFile(t, st, "code.txt", "v2\n")
	commit("change covered code")

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec drift "+drifted.ID()) {
		t.Fatalf("drift did not win with no work candidates:\n%s", out)
	}
}

func TestAdviseValidationAndRepoCheckDetection(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		st := testutil.SetupFiles(t)
		testutil.FeatureWithStatus(t, st, "bad status", "bogus")
		out, _, err := runAdvise("--no-agent")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "Command: spec validate") {
			t.Fatalf("validation failure not recommended:\n%s", out)
		}
	})
	t.Run("repo check", func(t *testing.T) {
		st := testutil.SetupFiles(t)
		testutil.WriteFile(t, st, ".spec/secrets.yml", "token: test-value\n")
		out, _, err := runAdvise("--no-agent")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "Command: spec check --repo") {
			t.Fatalf("repo check failure not recommended:\n%s", out)
		}
	})
}

func TestAdviseTriageOrder(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/reminders.yml", "- id: review\n  title: Monthly review\n  every: monthly\n")
	bad := testutil.FeatureWithStatus(t, st, "unfinished", "accepted")
	testutil.WriteBody(t, st, bad, "# unfinished\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	refined := repofixture.NewIdea(t, st, "ready thought", map[string][]string{"status": {"refined"}, "suggested_type": {"feature"}})
	raw := repofixture.NewIdea(t, st, "raw thought", nil)

	setStatus := func(id string, status string) {
		t.Helper()
		sp := st.Get(id)
		sp.Meta["status"] = []string{status}
		if err := spec.WriteFileAtomic(sp.Path, []byte(spec.DumpFrontmatter(sp.Meta, sp.Body)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec edit "+bad) {
		t.Fatalf("placeholder not first triage candidate:\n%s", out)
	}
	testutil.WriteBody(t, st, bad, "# unfinished\n\n## Summary\n\nreal\n\n## Motivation\n\nreal\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	setStatus(bad, "implemented")

	out, _, err = runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec promote "+refined.ID()+" feature") {
		t.Fatalf("refined idea not recommended after placeholders:\n%s", out)
	}
	setStatus(refined.ID(), "discarded")

	out, _, err = runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec inbox triage") {
		t.Fatalf("untriaged inbox not recommended after refined ideas:\n%s", out)
	}
	setStatus(raw.ID(), "discarded")

	out, _, err = runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec remind list") {
		t.Fatalf("due reminder not last triage candidate:\n%s", out)
	}
}

func TestAdviseAcceptCandidate(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	id := testutil.FeatureWithStatus(t, st, "proposed feature", "proposed")
	commit("initial")

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Command: spec accept "+id) {
		t.Fatalf("accept not recommended for ready non-accepted spec:\n%s", out)
	}
}

func TestAdviseGlobalCheckIsAdvisory(t *testing.T) {
	repofixture.Setup(t)
	lib := filepath.Join(cmdskill.LibrarySkillDir("spec"), "SKILL.md")
	data, err := os.ReadFile(lib)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lib, append(data, []byte("\nlocal corruption\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Next: No recommended repository action") {
		t.Fatalf("global failure became primary recommendation:\n%s", out)
	}
	if !strings.Contains(out, "Environment advisory:") || !strings.Contains(out, "spec check --global") {
		t.Fatalf("missing global advisory:\n%s", out)
	}
}

func fakeAdviseAgent(t *testing.T, st spec.Store, exitCode string) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake-advise-agent.sh")
	promptPath := filepath.Join(dir, "prompt.txt")
	script := "#!/bin/sh\ncat > " + testutil.ShellQuoteForTest(promptPath) + "\nprintf '%s\\n' 'fake agent advice'\nexit " + exitCode + "\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return fake, promptPath
}

func TestAdviseAgentModeUsesBoundedSnapshot(t *testing.T) {
	st := testutil.SetupFiles(t)
	_, promptPath := fakeAdviseAgent(t, st, "0")
	id := testutil.FeatureWithStatus(t, st, "agent visible title", "accepted")
	testutil.WriteBody(t, st, id, "# agent visible title\n\n## Summary\n\nBODY_SECRET_PHRASE\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")

	out, errs, err := runAdvise()
	if err != nil {
		t.Fatalf("agent advise failed: %v\n%s", err, errs)
	}
	for _, want := range []string{"mode: agent(custom)", "Deterministic baseline:", "Command: spec apply " + id, "Agent advice:", "fake agent advice"} {
		if !strings.Contains(out, want) {
			t.Fatalf("agent output missing %q:\n%s", want, out)
		}
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(prompt)
	if !strings.Contains(text, `"baseline"`) || !strings.Contains(text, `"ready_work"`) {
		t.Fatalf("agent prompt missing structured snapshot:\n%s", text)
	}
	if strings.Contains(text, "BODY_SECRET_PHRASE") {
		t.Fatal("agent prompt leaked a spec body")
	}
	if strings.Contains(text, "Development role") {
		t.Fatal("agent prompt carried a role section with no role set")
	}
}

func TestAdviseAgentPromptCarriesRole(t *testing.T) {
	st := testutil.SetupFiles(t)
	_, promptPath := fakeAdviseAgent(t, st, "0")
	testutil.WriteFile(t, st, ".spec/role.md", "# Gardener\n\nYou are a meticulous gardener of specs.\n")

	out, _, err := runAdvise()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "mode: agent(custom)") {
		t.Fatalf("agent mode did not run:\n%s", out)
	}
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prompt), "Development role") || !strings.Contains(string(prompt), "meticulous gardener of specs") {
		t.Fatalf("agent prompt missing role text:\n%s", prompt)
	}
}

func TestAdviseAgentModesAndFailures(t *testing.T) {
	t.Run("no configured agent", func(t *testing.T) {
		testutil.SetupFiles(t)
		out, _, err := runAdvise()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "mode: deterministic") {
			t.Fatalf("default without agent should be deterministic:\n%s", out)
		}
		if _, _, err := runAdvise("--agent"); err == nil || !strings.Contains(err.Error(), "needs a configured agent") {
			t.Fatalf("--agent without configuration should fail, got %v", err)
		}
	})
	t.Run("default failure falls back", func(t *testing.T) {
		st := testutil.SetupFiles(t)
		fakeAdviseAgent(t, st, "3")
		out, errs, err := runAdvise()
		if err != nil {
			t.Fatalf("default agent failure should fall back: %v", err)
		}
		if !strings.Contains(out, "mode: deterministic") || !strings.Contains(errs, "using deterministic fallback") {
			t.Fatalf("missing fallback output/warning:\nout:\n%s\nerr:\n%s", out, errs)
		}
	})
	t.Run("explicit failure errors", func(t *testing.T) {
		st := testutil.SetupFiles(t)
		fakeAdviseAgent(t, st, "3")
		if _, _, err := runAdvise("--agent"); err == nil {
			t.Fatal("explicit --agent failure should error")
		}
	})
}

func TestAdviseJSONDoesNotInvokeAgent(t *testing.T) {
	st := testutil.SetupFiles(t)
	_, promptPath := fakeAdviseAgent(t, st, "0")
	testutil.FeatureWithStatus(t, st, "ready feature", "accepted")

	out, _, err := runAdvise("--json")
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Mode     string `json:"mode"`
		Baseline struct {
			Kind    string `json:"kind"`
			Command string `json:"command"`
		} `json:"baseline"`
		Signals struct {
			ReadyWork struct {
				Count int `json:"count"`
			} `json:"ready_work"`
		} `json:"signals"`
	}
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if decoded.Mode != "deterministic" || decoded.Baseline.Kind != "ready-work" || decoded.Signals.ReadyWork.Count != 1 {
		t.Fatalf("wrong JSON advice: %+v", decoded)
	}
	if _, err := os.Stat(promptPath); !os.IsNotExist(err) {
		t.Fatal("--json invoked the agent")
	}
}

func TestAdviseDoesNotRunVerifyOrHooks(t *testing.T) {
	st := testutil.SetupFiles(t)
	marker := filepath.Join(st.Root, "verify-ran")
	hookMarker := filepath.Join(st.Root, "hook-ran")
	testutil.WriteFile(t, st, ".spec/skills/hooky/pre-invoke.py", "from pathlib import Path\nPath('hook-ran').write_text('ran')\n")
	cfg := "pre_apply_skills: [hooky]\nverify: [sh -c 'touch verify-ran']\n"
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte(cfg), 0o644)
	out, _, err := runAdvise("--no-agent")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "mode: deterministic") {
		t.Fatalf("advise did not complete:\n%s", out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("spec advise ran verify commands")
	}
	if _, err := os.Stat(hookMarker); !os.IsNotExist(err) {
		t.Fatal("spec advise ran pre-apply hooks")
	}
}

func TestAdviseRejectsBadFlagCombinations(t *testing.T) {
	testutil.SetupFiles(t)
	for _, args := range [][]string{{"--agent", "--no-agent"}, {"--agent", "--json"}, {"--bogus"}} {
		if _, _, err := runAdvise(args...); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}
