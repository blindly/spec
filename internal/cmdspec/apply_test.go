package cmdspec

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func runApply(ids []string, opts ApplyOpts, input string) (string, error) {
	var out bytes.Buffer
	err := CmdApply(strings.NewReader(input), &out, io.Discard, ids, opts)
	return out.String(), err
}

func TestApplyNoIdsSkipsProposed(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	acc := testutil.FeatureWithStatus(t, st, "approved", "accepted")
	prop := testutil.FeatureWithStatus(t, st, "not yet", "proposed")
	t.Setenv("FAKE_IMPLEMENT", acc+" "+prop)
	testutil.SetTerminal(t, false)
	out, err := runApply(nil, ApplyOpts{Yes: true}, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Applying "+acc) || strings.Contains(out, "Applying "+prop) {
		t.Fatalf("wrong scope:\n%s", out)
	}
	if st.Get(prop).Status() != "proposed" {
		t.Fatal("proposed spec was applied")
	}
}

func TestApplyNoIdsConfirmation(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	id := testutil.FeatureWithStatus(t, st, "confirm me", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	testutil.SetTerminal(t, true)

	for _, answer := range []string{"n\n", "\n", "maybe\n", ""} {
		out, err := runApply(nil, ApplyOpts{}, answer)
		if err == nil || !strings.Contains(err.Error(), "aborted") {
			t.Fatalf("answer %q: expected abort, got %v", answer, err)
		}
		if !strings.Contains(out, id) || !strings.Contains(out, "[y/N]") {
			t.Fatalf("targets not listed before prompt:\n%s", out)
		}
		if strings.Contains(out, "Applying") || st.Get(id).Status() != "accepted" {
			t.Fatalf("agent ran despite answer %q", answer)
		}
	}
	out, err := runApply(nil, ApplyOpts{}, "yes\n")
	if err != nil || st.Get(id).Status() != "implemented" {
		t.Fatalf("yes should run the agent: %v\n%s", err, out)
	}
}

func TestApplyNoIdsNonInteractive(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	id := testutil.FeatureWithStatus(t, st, "ci run", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	testutil.SetTerminal(t, false)
	if _, err := runApply(nil, ApplyOpts{}, ""); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected refusal mentioning --yes, got %v", err)
	}
	if st.Get(id).Status() != "accepted" {
		t.Fatal("agent ran without confirmation")
	}
	if out, err := runApply(nil, ApplyOpts{Yes: true}, ""); err != nil || strings.Contains(out, "[y/N]") {
		t.Fatalf("--yes should run without prompting: %v\n%s", err, out)
	}
}

func TestApplyExplicitIdAndPrintNeverPrompt(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	id := testutil.FeatureWithStatus(t, st, "named", "proposed")
	testutil.FeatureWithStatus(t, st, "accepted one", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	testutil.SetTerminal(t, false)
	if out, err := runApply([]string{id}, ApplyOpts{}, ""); err != nil || strings.Contains(out, "[y/N]") {
		t.Fatalf("explicit proposed id should run without prompting: %v\n%s", err, out)
	}
	if out, err := runApply(nil, ApplyOpts{Print: true}, ""); err != nil || strings.Contains(out, "[y/N]") || !strings.Contains(out, "apply prompt for") {
		t.Fatalf("--print should never prompt: %v\n%s", err, out)
	}
}

func TestApplyOutcomes(t *testing.T) {
	cases := []struct {
		name              string
		verify, implement string
		sleep, exit       string
		opts              ApplyOpts
		wantOK            bool
		wantOut, notInOut string
	}{
		{name: "exit 0 but not implemented", wantOut: "not implemented: agent finished but FEAT-001 is still accepted"},
		{name: "implemented, no verify", implement: "FEAT-001", wantOK: true, wantOut: "FEAT-001: implemented"},
		{name: "implemented, verify passes", verify: "verify: [true]\n", implement: "FEAT-001", wantOK: true, wantOut: "FEAT-001: implemented"},
		{name: "implemented, verify fails", verify: "verify: [false]\n", implement: "FEAT-001", wantOut: "verify failed"},
		{name: "--no-verify skips failing verify", verify: "verify: [false]\n", implement: "FEAT-001", opts: ApplyOpts{NoVerify: true}, wantOK: true, wantOut: "FEAT-001: implemented", notInOut: "Verifying"},
		{name: "timeout after finishing", verify: "agent_timeout: 1\n", implement: "FEAT-001", sleep: "5", wantOK: true, wantOut: "warning: agent timed out after 1s"},
		{name: "timeout without finishing", verify: "agent_timeout: 1\n", sleep: "5", wantOut: "timed out after 1s (status still accepted)"},
		{name: "agent error", exit: "3", wantOut: "FEAT-001: failed:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.FakeApplyAgent(t, st, c.verify)
			testutil.FeatureWithStatus(t, st, "outcome", "accepted")
			t.Setenv("FAKE_IMPLEMENT", c.implement)
			t.Setenv("FAKE_SLEEP", c.sleep)
			t.Setenv("FAKE_EXIT", c.exit)
			out, err := runApply([]string{"FEAT-001"}, c.opts, "")
			if (err == nil) != c.wantOK {
				t.Fatalf("ok=%v want %v (err %v)\n%s", err == nil, c.wantOK, err, out)
			}
			if !strings.Contains(out, c.wantOut) {
				t.Fatalf("missing %q:\n%s", c.wantOut, out)
			}
			if c.notInOut != "" && strings.Contains(out, c.notInOut) {
				t.Fatalf("unexpected %q:\n%s", c.notInOut, out)
			}
			if strings.Contains(out, " done") {
				t.Fatalf("old 'done' message printed:\n%s", out)
			}
		})
	}
}

func TestApplyMultipleTargetsContinueAndSummarize(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	a := testutil.FeatureWithStatus(t, st, "first fails", "accepted")
	b := testutil.FeatureWithStatus(t, st, "second works", "accepted")
	t.Setenv("FAKE_IMPLEMENT", b)
	out, err := runApply([]string{a, b}, ApplyOpts{}, "")
	if err == nil || !strings.Contains(err.Error(), "1 of 2") {
		t.Fatalf("expected 1 of 2 failure, got %v\n%s", err, out)
	}
	if st.Get(b).Status() != "implemented" {
		t.Fatalf("second spec didn't run after first failed:\n%s", out)
	}
	sum := out[strings.Index(out, "Summary:"):]
	if !strings.Contains(sum, a+"   not implemented") || !strings.Contains(sum, b+"   implemented") {
		t.Fatalf("bad summary:\n%s", sum)
	}
}

func TestApplyWorktreeSuccess(t *testing.T) {
	t.Run("uncommitted", func(t *testing.T) { testApplyWorktreeSuccess(t, false, false) })
	t.Run("committed", func(t *testing.T) { testApplyWorktreeSuccess(t, true, false) })
	t.Run("mixed", func(t *testing.T) { testApplyWorktreeSuccess(t, true, true) })
}

func testApplyWorktreeSuccess(t *testing.T, commitChanges, writeAfterCommit bool) {
	t.Helper()
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s, err := st.Create("task", "Fix parser", repofixture.FilledTemplate("task", "Fix parser"), map[string][]string{"status": {"accepted"}})
	if err != nil {
		t.Fatal(err)
	}
	testutil.FakeApplyAgent(t, st, "verify: [sh verify.sh]\n")
	testutil.WriteFile(t, st, "verify.sh", "#!/bin/sh\npwd > \"$VERIFY_OUT\"\n")
	os.Chmod(filepath.Join(st.Root, "verify.sh"), 0o755)
	commit("setup worktree apply")
	base := git.Must(st.Root, "rev-parse", "HEAD")
	if commitChanges {
		t.Setenv("FAKE_COMMIT", "1")
	}
	if writeAfterCommit {
		t.Setenv("FAKE_WRITE_AFTER_COMMIT", "uncommitted.txt")
	}
	verifyOut := filepath.Join(t.TempDir(), "verify-root")
	t.Setenv("VERIFY_OUT", verifyOut)
	t.Setenv("FAKE_IMPLEMENT", s.ID())
	t.Setenv("FAKE_WRITE", "worktree-change.txt")
	out, err := runApply([]string{s.ID()}, ApplyOpts{Worktree: true}, "")
	if err != nil || !strings.Contains(out, "implemented") {
		t.Fatalf("worktree apply failed: %v\n%s", err, out)
	}
	if st.Get(s.ID()).Status() != "implemented" {
		t.Fatal("worktree spec change was not applied")
	}
	if data, err := os.ReadFile(filepath.Join(st.Root, "worktree-change.txt")); err != nil || string(data) != "fake agent change\n" {
		t.Fatalf("worktree code change was not applied: %v %q", err, data)
	}
	if writeAfterCommit {
		if data, err := os.ReadFile(filepath.Join(st.Root, "uncommitted.txt")); err != nil || string(data) != "uncommitted agent change\n" {
			t.Fatalf("uncommitted change was not applied: %v %q", err, data)
		}
	}
	if head := git.Must(st.Root, "rev-parse", "HEAD"); head != base {
		t.Fatalf("main HEAD changed from %q to %q", base, head)
	}
	root, err := os.ReadFile(verifyOut)
	if err != nil || strings.TrimSpace(string(root)) == st.Root {
		t.Fatalf("verify ran outside the temporary worktree: %q, %v", root, err)
	}
	if list := git.Must(st.Root, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Fatalf("temporary worktree left behind:\n%s", list)
	}
}

func TestApplyWorktreeFailureAndEligibility(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s, err := st.Create("task", "Try fix", repofixture.FilledTemplate("task", "Try fix"), map[string][]string{"status": {"accepted"}})
	if err != nil {
		t.Fatal(err)
	}
	testutil.FakeApplyAgent(t, st, "")
	commit("setup failed worktree apply")
	t.Setenv("FAKE_WRITE", "discarded.txt")
	out, err := runApply([]string{s.ID()}, ApplyOpts{Worktree: true}, "")
	if err == nil || !strings.Contains(out, "not implemented") {
		t.Fatalf("failed worktree apply outcome: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "discarded.txt")); !os.IsNotExist(err) {
		t.Fatal("failed worktree change reached the main tree")
	}
	testutil.WriteFile(t, st, "README.md", "dirty\n")
	if out, err := runApply([]string{s.ID()}, ApplyOpts{Worktree: true}, ""); err == nil || !strings.Contains(out, "clean git work tree") {
		t.Fatalf("dirty repo did not refuse worktree apply: %v\n%s", err, out)
	}
	if _, err := runApply(nil, ApplyOpts{Worktree: true, Yes: true}, ""); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("bare worktree apply did not refuse: %v", err)
	}
}

func TestApplyWorktreeAddFailureCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script git hook")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("setup failed worktree creation")
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	hooks := t.TempDir()
	if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte("#!/bin/sh\necho checkout hook failed >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := git.Out(st.Root, "config", "core.hooksPath", hooks); err != nil {
		t.Fatalf("configure checkout hook: %v: %s", err, out)
	}
	before, err := git.Out(st.Root, "worktree", "list", "--porcelain")
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := newApplyWorktree(st.Root); err == nil || !strings.Contains(err.Error(), "checkout hook failed") {
		t.Fatalf("expected worktree add to fail in the checkout hook, got %v", err)
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Errorf("temporary worktree path left behind: %v, %v", entries, err)
	}
	if after, err := git.Out(st.Root, "worktree", "list", "--porcelain"); err != nil || after != before {
		t.Errorf("worktree registrations changed after failed add: %v\n%s", err, after)
	}
}
