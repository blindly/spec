package cmdspec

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

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func flowShellFixture(t *testing.T) spec.Store {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agents")
	}
	return spec.Store{Root: t.TempDir()}
}

func flowCommand(t *testing.T, fixtures spec.Store, name, script string) string {
	t.Helper()
	testutil.WriteFile(t, fixtures, name, script)
	return fmt.Sprintf("sh %q", filepath.Join(fixtures.Root, name))
}

func InvokeFlow(input string, args ...string) (string, error) {
	var out bytes.Buffer
	err := CmdFlow(strings.NewReader(input), &out, &out, args)
	return out.String(), err
}

func TestFlowFullLifecycle(t *testing.T) {
	if _, err := pythonInterpreter(); err != nil {
		t.Skip(err)
	}
	st := testutil.SetupFiles(t)
	f := flowShellFixture(t)
	commit := testutil.GitInit(t, st)
	id := testutil.FeatureWithStatus(t, st, "flow target", "draft")
	other := testutil.LiveFeature(t, st, "not part of flow", "app.go").ID()
	testutil.WriteFile(t, st, "app.go", "package app\n")
	testutil.WriteBody(t, st, id, testutil.PlaceholderFeatureBody())
	writePreApplyHookSkill(t, "acceptskill", preAcceptPreparingHook)
	writePreApplyHookSkill(t, "applyskill", preApplyConvertingHook)
	log := fmt.Sprintf("%q", filepath.Join(f.Root, "runs"))
	design := flowCommand(t, f, "design.sh", "cat >/dev/null\necho refine >> "+log+"\ncat <<'END'\n"+strings.NewReplacer("TODO", "refined motivation", "\n\nreal\n", "\n\ns\n").Replace(testutil.PlaceholderFeatureBody())+"END\n")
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
	testutil.WriteFile(t, st, ".spec/config.yml", fmt.Sprintf("design_agent_cmd: %s\nimplementation_agent_cmd: %s\nreview_agent_cmd: %s\nagent_cmd: %s\nverify: [%s]\nskills: [acceptskill, applyskill]\npre_accept_skills: [acceptskill]\npre_apply_skills: [applyskill]\n", design, impl, review, review, verify))
	commit("baseline")
	testutil.SetTerminal(t, true)
	out, err := InvokeFlow("yes\n", id)
	if err != nil {
		t.Fatalf("flow failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "Plan: refine → accept → apply → review", "pre-accept acceptskill", "pre-apply applyskill", id+": implemented", "acceptance: satisfied", "verdict: clean", "run: spec commit")
	if strings.Count(out, "[y/N]") != 1 || st.Get(id).Status() != "implemented" {
		t.Fatalf("flow did not confirm once and implement:\n%s", out)
	}
	if got := testutil.ReadTextFile(t, filepath.Join(f.Root, "runs")); got != "refine\napply\nverify\nacceptance\ndrift\nreview\n" {
		t.Fatalf("stage agent order = %q\n%s", got, out)
	}
	testutil.WantText(t, st.Get(other).Body, "# Drift reviewed")
	testutil.WantText(t, testutil.ReadTextFile(t, filepath.Join(f.Root, "impl-prompt")), "hook conversion marker", "refined motivation")
	prompt := testutil.ReadTextFile(t, filepath.Join(f.Root, "review-prompt"))
	testutil.WantText(t, prompt, "## Spec "+id, "app.txt")
	if strings.Contains(prompt, "## Spec "+other) {
		t.Fatal("review was not scoped to the flow target")
	}
	if runs := agent.ReadJournal(st.Root); len(runs) != 1 || !runs[0].OK || runs[0].Target != id {
		t.Fatalf("apply journal = %+v", runs)
	}
	if status, err := git.Out(st.Root, "status", "--short"); err != nil || !strings.Contains(status, "?? app.txt") {
		t.Fatalf("flow should leave changes uncommitted: %q, %v", status, err)
	}
}

func TestFlowRefineAndAcceptBounds(t *testing.T) {
	st := testutil.SetupFiles(t)
	f := flowShellFixture(t)
	design := flowCommand(t, f, "design.sh", "cat >/dev/null\nprintf '# refined\\n'\n")
	testutil.WriteFile(t, st, ".spec/config.yml", "design_agent_cmd: "+design+"\nimplementation_agent_cmd: sh nonexistent.sh\n")
	testutil.SetTerminal(t, false)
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
			id := testutil.FeatureWithStatus(t, st, tt.name, "draft")
			if tt.unfinished {
				testutil.WriteBody(t, st, id, testutil.PlaceholderFeatureBody())
			}
			out, err := InvokeFlow("", append([]string{"--yes", id, "--to=accept"}, tt.flags...)...)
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
	st := repofixture.Setup(t)
	f := flowShellFixture(t)
	id := testutil.FeatureWithStatus(t, st, "ready after covers", "proposed")
	body := st.Get(id).Body
	design := flowCommand(t, f, "design.sh", "cat >/dev/null\ncat <<'END'\n"+body+"\nSPEC-COVERS: app.go\nEND\n")
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: [spec-ready]\ndesign_agent_cmd: "+design+"\n")
	// The managed hook runs a root-local validator. Do not depend on PATH.
	if err := os.WriteFile(filepath.Join(st.Root, "spec"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := InvokeFlow("", id, "--yes", "--to", "accept")
	if err != nil || st.Get(id).Status() != "accepted" || !slices.Equal(st.Get(id).Field("covers"), []string{"app.go"}) {
		t.Fatalf("readiness remediation failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "missing covers: declaration", "Plan: refine → accept", "OK    pre-accept spec-ready")
}

func TestFlowVerifyFailureResumesAtApply(t *testing.T) {
	st := testutil.SetupFiles(t)
	f := flowShellFixture(t)
	id := testutil.FeatureWithStatus(t, st, "verify and retry", "draft")
	commit := testutil.GitInit(t, st)
	_ = testutil.LiveFeature(t, st, "other", "app.go")
	testutil.WriteFile(t, st, "app.go", "package app\n")
	// Custom wrappers that still signal completion by changing the status
	// must also be resumable after verify fails.
	testutil.FakeApplyAgent(t, st, "verify: ["+flowCommand(t, f, "verify.sh", "test -f verify-ok\n")+"]\nacceptance_review: off\n")
	t.Setenv("FAKE_IMPLEMENT", id)
	t.Setenv("FAKE_WRITE", "app.go")
	commit("baseline")
	out, err := InvokeFlow("", id, "--yes")
	if err == nil || !strings.Contains(err.Error(), "failed at apply: verify failed") || st.Get(id).Status() != "accepted" {
		t.Fatalf("flow should stop at verify failure with spec still accepted: %v\n%s", err, out)
	}
	if strings.Contains(out, "Reviewing") || strings.Contains(out, "Flow finished") {
		t.Fatalf("flow continued after a failure:\n%s", out)
	}
	testutil.WriteFile(t, st, "verify-ok", "")
	t.Setenv("FAKE_WRITE", "")
	out, err = InvokeFlow("", id, "--yes", "--to", "apply")
	if err != nil || st.Get(id).Status() != "implemented" {
		t.Fatalf("flow retry failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "Plan: apply (agents: implementation)", "implemented")
}

// TestFlowProcess runs a real CLI entry point in a child process for the
// interruption test. The verify fixture may kill only that process.
func TestFlowProcess(t *testing.T) {
	if len(os.Args) == 5 && os.Args[2] == "--" && os.Args[3] == "flow-test-child" {
		os.Exit(cli.ExitStatus(CmdFlow(os.Stdin, os.Stdout, os.Stderr, []string{os.Args[4], "--yes", "--to", "apply"}), os.Stderr))
	}
}

func TestFlowInterruptedDuringVerification(t *testing.T) {
	st := testutil.SetupFiles(t)
	f := flowShellFixture(t)
	id := testutil.FeatureWithStatus(t, st, "interrupt me", "draft")
	impl := flowCommand(t, f, "impl.sh", "cat >/dev/null\necho '"+flowImplementationComplete+"'\n")
	verify := flowCommand(t, f, "verify.sh", "if [ ! -f verify-started ]; then\n  touch verify-started\n  kill -KILL \"$PPID\"\nfi\n")
	testutil.WriteFile(t, st, ".spec/config.yml", fmt.Sprintf("implementation_agent_cmd: %s\nverify: [%s]\nacceptance_review: off\ndrift_review: none\n", impl, verify))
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
	out, err := InvokeFlow("", id, "--yes", "--to", "apply")
	if err != nil || st.Get(id).Status() != "implemented" {
		t.Fatalf("flow retry failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "Plan: apply (agents: implementation)")
}

func TestFlowPrintAndDeclineAreReadOnly(t *testing.T) {
	st := testutil.SetupFiles(t)
	f := flowShellFixture(t)
	commit := testutil.GitInit(t, st)
	id := testutil.FeatureWithStatus(t, st, "dry run", "draft")
	testutil.WriteBody(t, st, id, testutil.PlaceholderFeatureBody())
	marker := filepath.Join(f.Root, "agent-called")
	agentCmd := flowCommand(t, f, "agent.sh", fmt.Sprintf("touch %q\nexit 7\n", marker))
	// A missing hook would error if a supposedly read-only path invoked it.
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: "+agentCmd+"\npre_accept_skills: [missing]\npre_apply_skills: [missing]\n")
	commit("baseline")
	testutil.SetTerminal(t, false)
	out, err := InvokeFlow("", "--print", id)
	if err != nil {
		t.Fatalf("preview failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "Plan: refine → accept → apply → review", "refine prompt for "+id, "apply prompt for "+id, "review prompt for "+id)
	if strings.Contains(out, "[y/N]") {
		t.Fatalf("preview asked for approval:\n%s", out)
	}
	if out, err := InvokeFlow("", id); err == nil || !strings.Contains(err.Error(), "requires --yes") {
		t.Fatalf("noninteractive run without --yes: %v\n%s", err, out)
	}
	testutil.SetTerminal(t, true)
	if out, err := InvokeFlow("no\n", id); err == nil || !strings.Contains(err.Error(), "aborted") {
		t.Fatalf("declined run: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("agent was executed: %v", err)
	}
	if _, err := os.Stat(agent.JournalPath(st.Root)); !os.IsNotExist(err) {
		t.Fatalf("journal was created: %v", err)
	}
	if status, err := git.Out(st.Root, "status", "--porcelain", "--ignored"); err != nil || strings.Contains(status, ".spec/tmp") || st.Get(id).Status() != "draft" {
		t.Fatalf("flow preview mutated repository: %q, %v", status, err)
	}
	if status, err := git.Out(st.Root, "status", "--porcelain"); err != nil || status != "" {
		t.Fatalf("flow preview dirtied repository: %q, %v", status, err)
	}
}

func TestFlowPrintOmitsRefineWithoutDesignAgent(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)
	id := testutil.FeatureWithStatus(t, st, "preview", "draft")
	testutil.WriteBody(t, st, id, testutil.PlaceholderFeatureBody())
	// No agent commands at all: execution would skip refine, so the
	// preview must not promise a stage (or prompt) that would not run.
	testutil.WriteFile(t, st, ".spec/config.yml", "")
	out, err := InvokeFlow("", "--print", id)
	if err != nil {
		t.Fatalf("preview failed: %v\n%s", err, out)
	}
	testutil.WantText(t, out, "refine: skipped (", "no design agent configured", "Plan: accept → apply → review")
	if strings.Contains(out, "refine prompt for "+id) {
		t.Fatalf("preview emitted a refine prompt for a stage that would not run:\n%s", out)
	}
}

func TestFlowRefusesIneligibleTargets(t *testing.T) {
	st := testutil.SetupFiles(t)
	idea, err := st.Create("idea", "an idea", "# Idea\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	archived := testutil.FeatureWithStatus(t, st, "archived", "rejected")
	if err := CmdArchive(io.Discard, []string{archived}); err != nil {
		t.Fatal(err)
	}
	done := testutil.FeatureWithStatus(t, st, "done", "deprecated")
	deferred := testutil.FeatureWithStatus(t, st, "deferred", "draft")
	if err := CmdDefer(io.Discard, []string{deferred}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ id, flag, want string }{
		{idea.ID(), "--force", "spec promote " + idea.ID()},
		{archived, "--force", "is archived"},
		{done, "--force", "done status deprecated"},
		{deferred, "--no-refine", "is deferred"},
	} {
		if _, err := InvokeFlow("", tt.id, "--yes", tt.flag, "--to=accept"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("flow %s %s: got %v, want %s", tt.id, tt.flag, err, tt.want)
		}
	}
	testutil.WriteBody(t, st, deferred, testutil.PlaceholderFeatureBody())
	if out, err := InvokeFlow("", deferred, "--force", "--yes", "--no-refine", "--to=accept"); err == nil || !strings.Contains(out, "unresolved template placeholder") {
		t.Fatalf("--force bypassed an accept gate: %v\n%s", err, out)
	}
	testutil.WriteBody(t, st, deferred, "# Deferred\n\nReady now.\n")
	if out, err := InvokeFlow("", deferred, "--force", "--yes", "--to=accept"); err != nil || st.Get(deferred).Status() != "accepted" || !st.Get(deferred).IsDeferred() {
		t.Fatalf("--force did not allow the deferred spec: %v\n%s", err, out)
	}
}
