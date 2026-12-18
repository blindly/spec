package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFlowPlan(t *testing.T) {
	for _, tt := range []struct {
		name, status string
		opts         flowOpts
		needsRefine  bool
		want         []flowStage
	}{
		{"draft", "draft", flowOpts{}, true, flowStages},
		{"ready proposed", "proposed", flowOpts{}, false, []flowStage{flowAccept, flowApply, flowReview}},
		{"accepted", "accepted", flowOpts{}, true, []flowStage{flowApply, flowReview}},
		{"implemented", "implemented", flowOpts{}, true, []flowStage{flowReview}},
		{"bounded", "draft", flowOpts{from: flowAccept, to: flowApply}, true, []flowStage{flowAccept, flowApply}},
		{"no refine wins", "draft", flowOpts{noRefine: true, forceRefine: true, to: flowAccept}, true, []flowStage{flowAccept}},
		{"bound passed", "accepted", flowOpts{to: flowAccept}, true, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Spec{Meta: map[string][]string{"status": {tt.status}}}
			if got := planFlow(s, tt.opts, tt.needsRefine); !slices.Equal(got, tt.want) {
				t.Fatalf("plan = %v; want %v", got, tt.want)
			}
		})
	}
	for _, args := range [][]string{
		{}, {"FEAT-001", "FEAT-002"}, {"--bad", "FEAT-001"}, {"FEAT-001", "--to"},
		{"--from=acceptance", "FEAT-001"}, {"--from", "review", "--to=apply", "FEAT-001"},
	} {
		if _, _, err := parseFlowArgs(args); err == nil {
			t.Errorf("accepted invalid args %v", args)
		}
	}
	out := new(bytes.Buffer)
	if code := run([]string{"flow", "--help"}, out, io.Discard); code != 0 || !strings.Contains(out.String(), "--force-refine") {
		t.Fatalf("flow help exit %d: %s", code, out)
	}
	if got := completeCandidates(completionTable["flow"].flagArgs["--to"]); !slices.Equal(got, []string{"refine", "accept", "apply", "review"}) {
		t.Fatalf("flow bound completions = %v", got)
	}
}

func flowShellFixture(t *testing.T) Store {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agents")
	}
	return Store{Root: t.TempDir()}
}

func flowCommand(t *testing.T, fixtures Store, name, script string) string {
	t.Helper()
	writeFile(t, fixtures, name, script)
	return fmt.Sprintf("sh %q", filepath.Join(fixtures.Root, name))
}

func invokeFlow(input string, args ...string) (string, error) {
	var out bytes.Buffer
	err := cmdFlow(strings.NewReader(input), &out, &out, args)
	return out.String(), err
}

func wantFlowText(t *testing.T, out string, fragments ...string) {
	t.Helper()
	for _, want := range fragments {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestFlowFullLifecycle(t *testing.T) {
	if _, err := pythonInterpreter(); err != nil {
		t.Skip(err)
	}
	st := setupRepo(t)
	f := flowShellFixture(t)
	commit := gitInit(t, st)
	id := featureWithStatus(t, st, "flow target", "draft")
	other := liveFeature(t, st, "not part of flow", "app.go").ID()
	writeFile(t, st, "app.go", "package app\n")
	writeBody(t, st, id, placeholderFeatureBody())
	writePreApplyHookSkill(t, "acceptskill", preAcceptPreparingHook)
	writePreApplyHookSkill(t, "applyskill", preApplyConvertingHook)
	log := fmt.Sprintf("%q", filepath.Join(f.Root, "runs"))
	design := flowCommand(t, f, "design.sh", "cat >/dev/null\necho refine >> "+log+"\ncat <<'END'\n"+strings.NewReplacer("TODO", "refined motivation", "\n\nreal\n", "\n\ns\n").Replace(placeholderFeatureBody())+"END\n")
	impl := flowCommand(t, f, "impl.sh", "cat > "+fmt.Sprintf("%q", filepath.Join(f.Root, "impl-prompt"))+"\necho apply >> "+log+"\necho work > app.txt\necho '// changed by apply' >> app.go\necho '"+flowImplementationComplete+"'\n")
	verify := flowCommand(t, f, "verify.sh", "echo verify >> "+log+"\ntest -f app.txt\n")
	review := flowCommand(t, f, "review.sh", fmt.Sprintf(`prompt=$(cat)
if printf '%%s\n' "$prompt" | grep -q 'You are checking whether a spec still describes'; then
  echo drift >> %s
  printf 'VERDICT: stale\nREASON: new behavior\n\n# Drift reviewed\n'
elif printf '%%s\n' "$prompt" | grep -q '^acceptance: satisfied'; then
  echo acceptance >> %s
  echo 'acceptance: satisfied'
else
  echo review >> %s
  printf '%%s\n' "$prompt" > %q
  echo 'verdict: clean'
fi
`, log, log, log, filepath.Join(f.Root, "review-prompt")))
	writeFile(t, st, ".spec/config.yml", fmt.Sprintf("design_agent_cmd: %s\nimplementation_agent_cmd: %s\nreview_agent_cmd: %s\nagent_cmd: %s\nverify: [%s]\nskills: [acceptskill, applyskill]\npre_accept_skills: [acceptskill]\npre_apply_skills: [applyskill]\n", design, impl, review, review, verify))
	commit("baseline")
	setTerminal(t, true)
	out, err := invokeFlow("yes\n", id)
	if err != nil {
		t.Fatalf("flow failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "Plan: refine → accept → apply → review", "pre-accept acceptskill", "pre-apply applyskill", id+": implemented", "acceptance: satisfied", "verdict: clean", "run: spec commit")
	if strings.Count(out, "[y/N]") != 1 || st.Get(id).Status() != "implemented" {
		t.Fatalf("flow did not confirm once and implement:\n%s", out)
	}
	if got := readTextFile(t, filepath.Join(f.Root, "runs")); got != "refine\napply\nverify\nacceptance\ndrift\nreview\n" {
		t.Fatalf("stage agent order = %q\n%s", got, out)
	}
	wantFlowText(t, st.Get(other).Body, "# Drift reviewed")
	wantFlowText(t, readTextFile(t, filepath.Join(f.Root, "impl-prompt")), "hook conversion marker", "refined motivation")
	prompt := readTextFile(t, filepath.Join(f.Root, "review-prompt"))
	wantFlowText(t, prompt, "## Spec "+id, "app.txt")
	if strings.Contains(prompt, "## Spec "+other) {
		t.Fatal("review was not scoped to the flow target")
	}
	if runs := readApplyJournal(st.Root); len(runs) != 1 || !runs[0].OK || runs[0].Target != id {
		t.Fatalf("apply journal = %+v", runs)
	}
	if status, err := gitOut(st.Root, "status", "--short"); err != nil || !strings.Contains(status, "?? app.txt") {
		t.Fatalf("flow should leave changes uncommitted: %q, %v", status, err)
	}
}

func TestFlowRefineAndAcceptBounds(t *testing.T) {
	st := setupRepo(t)
	f := flowShellFixture(t)
	design := flowCommand(t, f, "design.sh", "cat >/dev/null\nprintf '# refined\\n'\n")
	writeFile(t, st, ".spec/config.yml", "design_agent_cmd: "+design+"\nimplementation_agent_cmd: sh nonexistent.sh\n")
	setTerminal(t, false)
	for _, tt := range []struct {
		name                     string
		flags                    []string
		unfinished, refine, fail bool
	}{
		{name: "ready"},
		{name: "explicit restart", flags: []string{"--from", "accept", "--force-refine"}},
		{name: "forced refinement", flags: []string{"--force-refine"}, refine: true},
		{name: "skip even when needed", flags: []string{"--no-refine", "--force-refine"}, unfinished: true, fail: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id := featureWithStatus(t, st, tt.name, "draft")
			if tt.unfinished {
				writeBody(t, st, id, placeholderFeatureBody())
			}
			out, err := invokeFlow("", append([]string{"--yes", id, "--to=accept"}, tt.flags...)...)
			if tt.fail {
				if err == nil || !strings.Contains(err.Error(), "failed at accept") || st.Get(id).Status() != "draft" {
					t.Fatalf("accept must reject unresolved placeholders: %v\n%s", err, out)
				}
			} else if err != nil || st.Get(id).Status() != "accepted" || strings.Contains(out, "Applying") {
				t.Fatalf("bounded flow did not stop after accept: %v\n%s", err, out)
			}
			if strings.Contains(out, "Refining "+id) != tt.refine {
				t.Fatalf("unexpected refine execution:\n%s", out)
			}
		})
	}
}

func TestFlowRemediatesManagedReadiness(t *testing.T) {
	if _, err := pythonInterpreter(); err != nil {
		t.Skip(err)
	}
	st := setupRepo(t)
	f := flowShellFixture(t)
	id := featureWithStatus(t, st, "ready after covers", "proposed")
	body := st.Get(id).Body
	design := flowCommand(t, f, "design.sh", "cat >/dev/null\ncat <<'END'\n"+body+"\nSPEC-COVERS: app.go\nEND\n")
	writeFile(t, st, ".spec/config.yml", "pre_accept_skills: [spec-ready]\ndesign_agent_cmd: "+design+"\n")
	// The managed hook runs a root-local validator. Do not depend on PATH.
	if err := os.WriteFile(filepath.Join(st.Root, "spec"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := invokeFlow("", id, "--yes", "--to", "accept")
	if err != nil || st.Get(id).Status() != "accepted" || !slices.Equal(st.Get(id).Field("covers"), []string{"app.go"}) {
		t.Fatalf("readiness remediation failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "missing covers: declaration", "Plan: refine → accept", "OK    pre-accept spec-ready")
}

func TestFlowVerifyFailureResumesAtApply(t *testing.T) {
	st := setupRepo(t)
	f := flowShellFixture(t)
	id := featureWithStatus(t, st, "verify and retry", "draft")
	commit := gitInit(t, st)
	_ = liveFeature(t, st, "other", "app.go")
	writeFile(t, st, "app.go", "package app\n")
	// Custom wrappers that still signal completion by changing the status
	// must also be resumable after verify fails.
	fakeApplyAgent(t, st, "verify: ["+flowCommand(t, f, "verify.sh", "test -f verify-ok\n")+"]\nacceptance_review: off\n")
	t.Setenv("FAKE_IMPLEMENT", id)
	t.Setenv("FAKE_WRITE", "app.go")
	commit("baseline")
	out, err := invokeFlow("", id, "--yes")
	if err == nil || !strings.Contains(err.Error(), "failed at apply: verify failed") || st.Get(id).Status() != "accepted" {
		t.Fatalf("flow should stop at verify failure with spec still accepted: %v\n%s", err, out)
	}
	if strings.Contains(out, "Reviewing") || strings.Contains(out, "Flow finished") {
		t.Fatalf("flow continued after a failure:\n%s", out)
	}
	writeFile(t, st, "verify-ok", "")
	t.Setenv("FAKE_WRITE", "")
	out, err = invokeFlow("", id, "--yes", "--to", "apply")
	if err != nil || st.Get(id).Status() != "implemented" {
		t.Fatalf("flow retry failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "Plan: apply (agents: implementation)", "implemented")
}

// TestFlowProcess runs a real CLI entry point in a child process for the
// interruption test. The verify fixture may kill only that process.
func TestFlowProcess(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" && os.Args[3] == "flow-test-child" {
		os.Exit(run([]string{"flow", os.Args[4], "--yes", "--to", "apply"}, os.Stdout, os.Stderr))
	}
}

func TestFlowInterruptedDuringVerification(t *testing.T) {
	st := setupRepo(t)
	f := flowShellFixture(t)
	id := featureWithStatus(t, st, "interrupt me", "draft")
	impl := flowCommand(t, f, "impl.sh", "cat >/dev/null\necho '"+flowImplementationComplete+"'\n")
	verify := flowCommand(t, f, "verify.sh", "if [ ! -f verify-started ]; then\n  touch verify-started\n  kill -KILL \"$PPID\"\nfi\n")
	writeFile(t, st, ".spec/config.yml", fmt.Sprintf("implementation_agent_cmd: %s\nverify: [%s]\nacceptance_review: off\ndrift_review: none\n", impl, verify))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFlowProcess$", "--", "flow-test-child", id)
	cmd.Dir = st.Root
	if out, err := cmd.CombinedOutput(); err == nil || ctx.Err() != nil || !strings.Contains(string(out), "Verifying "+id) {
		t.Fatalf("flow was not interrupted during verify: %v\n%s", err, out)
	}
	if got := st.Get(id).Status(); got != "accepted" {
		t.Fatalf("interrupted flow left the spec %s, want accepted", got)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "verify-started")); err != nil {
		t.Fatalf("verify did not run: %v", err)
	}
	out, err := invokeFlow("", id, "--yes", "--to", "apply")
	if err != nil || st.Get(id).Status() != "implemented" {
		t.Fatalf("flow retry failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "Plan: apply (agents: implementation)")
}

func TestFlowPrintAndDeclineAreReadOnly(t *testing.T) {
	st := setupRepo(t)
	f := flowShellFixture(t)
	commit := gitInit(t, st)
	id := featureWithStatus(t, st, "dry run", "draft")
	writeBody(t, st, id, placeholderFeatureBody())
	marker := filepath.Join(f.Root, "agent-called")
	agent := flowCommand(t, f, "agent.sh", fmt.Sprintf("touch %q\nexit 7\n", marker))
	// A missing hook would error if a supposedly read-only path invoked it.
	writeFile(t, st, ".spec/config.yml", "agent_cmd: "+agent+"\npre_accept_skills: [missing]\npre_apply_skills: [missing]\n")
	commit("baseline")
	setTerminal(t, false)
	out, err := invokeFlow("", "--print", id)
	if err != nil {
		t.Fatalf("preview failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "Plan: refine → accept → apply → review", "refine prompt for "+id, "apply prompt for "+id, "review prompt for "+id)
	if strings.Contains(out, "[y/N]") {
		t.Fatalf("preview asked for approval:\n%s", out)
	}
	if out, err := invokeFlow("", id); err == nil || !strings.Contains(err.Error(), "requires --yes") {
		t.Fatalf("noninteractive run without --yes: %v\n%s", err, out)
	}
	setTerminal(t, true)
	if out, err := invokeFlow("no\n", id); err == nil || !strings.Contains(err.Error(), "aborted") {
		t.Fatalf("declined run: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("agent was executed: %v", err)
	}
	if _, err := os.Stat(applyJournalPath(st.Root)); !os.IsNotExist(err) {
		t.Fatalf("journal was created: %v", err)
	}
	if status, err := gitOut(st.Root, "status", "--porcelain", "--ignored"); err != nil || strings.Contains(status, ".spec/tmp") || st.Get(id).Status() != "draft" {
		t.Fatalf("flow preview mutated repository: %q, %v", status, err)
	}
	if status, err := gitOut(st.Root, "status", "--porcelain"); err != nil || status != "" {
		t.Fatalf("flow preview dirtied repository: %q, %v", status, err)
	}
}

func TestFlowPrintOmitsRefineWithoutDesignAgent(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	id := featureWithStatus(t, st, "preview", "draft")
	writeBody(t, st, id, placeholderFeatureBody())
	// No agent commands at all: execution would skip refine, so the
	// preview must not promise a stage (or prompt) that would not run.
	writeFile(t, st, ".spec/config.yml", "")
	out, err := invokeFlow("", "--print", id)
	if err != nil {
		t.Fatalf("preview failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "refine: skipped (", "no design agent configured", "Plan: accept → apply → review")
	if strings.Contains(out, "refine prompt for "+id) {
		t.Fatalf("preview emitted a refine prompt for a stage that would not run:\n%s", out)
	}
}

func TestFlowRefusesIneligibleTargets(t *testing.T) {
	st := setupRepo(t)
	idea, err := st.Create("idea", "an idea", "# Idea\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	archived := featureWithStatus(t, st, "archived", "rejected")
	if err := cmdArchive(io.Discard, []string{archived}); err != nil {
		t.Fatal(err)
	}
	done := featureWithStatus(t, st, "done", "deprecated")
	deferred := featureWithStatus(t, st, "deferred", "draft")
	if err := cmdDefer(io.Discard, []string{deferred}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ id, flag, want string }{
		{idea.ID(), "--force", "spec promote " + idea.ID()},
		{archived, "--force", "is archived"},
		{done, "--force", "done status deprecated"},
		{deferred, "--no-refine", "is deferred"},
	} {
		if _, err := invokeFlow("", tt.id, "--yes", tt.flag, "--to=accept"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("flow %s %s: got %v, want %s", tt.id, tt.flag, err, tt.want)
		}
	}
	writeBody(t, st, deferred, placeholderFeatureBody())
	if out, err := invokeFlow("", deferred, "--force", "--yes", "--no-refine", "--to=accept"); err == nil || !strings.Contains(out, "unresolved template placeholder") {
		t.Fatalf("--force bypassed an accept gate: %v\n%s", err, out)
	}
	writeBody(t, st, deferred, "# Deferred\n\nReady now.\n")
	if out, err := invokeFlow("", deferred, "--force", "--yes", "--to=accept"); err != nil || st.Get(deferred).Status() != "accepted" || !st.Get(deferred).IsDeferred() {
		t.Fatalf("--force did not allow the deferred spec: %v\n%s", err, out)
	}
}

func TestFlowReviewFindingsAndCleanTree(t *testing.T) {
	st, s, commit, promptFile := reviewRepo(t, "verdict: findings\n", "review_agent_cmd")
	out, err := invokeFlow("", s.ID(), "--yes")
	if err != nil {
		t.Fatalf("clean tree failed: %v\n%s", err, out)
	}
	wantFlowText(t, out, "Plan: review (agents: review)", "review: skipped (nothing to review)")
	if _, err := os.Stat(promptFile); !os.IsNotExist(err) {
		t.Fatalf("agent ran on clean tree: %v", err)
	}
	writeFile(t, st, "app.go", "package app // edited\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"flow", s.ID(), "--yes"}, &stdout, &stderr); code == 0 {
		t.Fatalf("findings did not fail flow:\n%s", &stdout)
	}
	path := ".spec/tmp/REVIEW_" + s.ID() + ".md"
	wantFlowText(t, stdout.String(), "verdict: findings", "Review report: "+path)
	wantFlowText(t, stderr.String(), "failed at review: findings", path)
	wantFlowText(t, readTextFile(t, filepath.Join(st.Root, path)), "verdict: findings")
	commit("resolved review")
	if out, err := invokeFlow("", s.ID(), "--yes"); err != nil || !strings.Contains(out, "review: skipped (nothing to review)") {
		t.Fatalf("review rerun failed on a clean tree: %v\n%s", err, out)
	}
}
