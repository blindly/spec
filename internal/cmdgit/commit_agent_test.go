package cmdgit

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

// fakeCommitAgent installs an agent_cmd that saves its prompt and
// replies with the canned message.
func fakeCommitAgent(t *testing.T, st spec.Store, output string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte(output), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755)
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	return promptFile
}

// FEAT-038: --agent asks the configured agent for the message and,
// on uncovered commits, an honest Spec-Exempt reason.
func TestSpecCommitAgent(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	// agent emits a message carrying its own exemption → kept verbatim
	promptFile := fakeCommitAgent(t, st,
		"fix empty-config panic\n\nSpec-Exempt: restores REQ-017 documented behavior\n")
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	if err := CmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); !strings.Contains(m, "fix empty-config panic") ||
		!strings.Contains(m, "Spec-Exempt: restores REQ-017 documented behavior") ||
		strings.Contains(m, "spec auto-commit") {
		t.Fatalf("want agent message verbatim:\n%s", m)
	}
	prompt, _ := os.ReadFile(promptFile)
	if !strings.Contains(string(prompt), "foo.go") ||
		!strings.Contains(string(prompt), "No spec under specs/") {
		t.Fatalf("prompt should carry the staged files and coverage state:\n%s", prompt)
	}

	// An unattested agent message is rejected before creating a commit.
	before := testutil.LastCommitMsg(t, st)
	fakeCommitAgent(t, st, "add experimental flag\n")
	testutil.WriteFile(t, st, "bar.go", "package x\n")
	errs.Reset()
	if err := CmdCommit(&out, &errs, []string{"--agent"}); err == nil || !strings.Contains(err.Error(), "commit blocked") {
		t.Fatalf("expected coverage refusal, got %v", err)
	}
	if got := testutil.LastCommitMsg(t, st); got != before {
		t.Fatalf("refused commit changed HEAD: %q", got)
	}
	// an agent fix: prefix attests on its own — no trailer appended
	fakeCommitAgent(t, st, "fix: flaky test teardown\n")
	testutil.WriteFile(t, st, "test.go", "package x\n")
	errs.Reset()
	if err := CmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); strings.Contains(m, "Spec-Exempt") {
		t.Fatalf("fix: prefix attests without a trailer:\n%s", m)
	}
	if errs.String() != "" {
		t.Fatalf("fix: prefix should commit silently:\n%s", errs.String())
	}

	// -m beats --agent, noted on stderr
	testutil.WriteFile(t, st, "baz.go", "package x\n")
	errs.Reset()
	if err := CmdCommit(&out, &errs, []string{"--agent", "-m", "explicit", "--exempt", "ok"}); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); !strings.HasPrefix(m, "explicit") {
		t.Fatalf("want explicit message:\n%s", m)
	}
	if !strings.Contains(errs.String(), "--agent ignored") {
		t.Fatalf("want ignored note:\n%s", errs.String())
	}

	// covered commit + --agent: agent message used, no trailer
	fakeCommitAgent(t, st, "add FEAT-009 spec\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	testutil.WriteFile(t, st, "more.go", "package x\n")
	if err := CmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(testutil.LastCommitMsg(t, st), "Spec-Exempt") {
		t.Fatal("spec-covered commit should not attest")
	}
}

// FEAT-038: --agent without a configured agent fails visibly.
func TestSpecCommitAgentUnconfigured(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	err := CmdCommit(io.Discard, io.Discard, []string{"--agent"})
	if err == nil || !strings.Contains(err.Error(), "configured agent") {
		t.Fatalf("want configured-agent error: %v", err)
	}
}

// FEAT-038: a configured agent writes the message by default;
// --no-agent opts a single commit back to the offline summary, and
// commit_agent: false disables the default entirely.
func TestSpecCommitAgentDefault(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	promptFile := fakeCommitAgent(t, st, "fix: handle nil map\n")

	// bare commit uses the configured agent by default
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	if err := CmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); !strings.Contains(m, "fix: handle nil map") {
		t.Fatalf("want agent message by default:\n%s", m)
	}
	if prompt, _ := os.ReadFile(promptFile); len(prompt) == 0 {
		t.Fatal("agent was not invoked")
	}

	// --no-agent falls back to the offline summary
	testutil.WriteFile(t, st, "bar.go", "package x\n")
	errs.Reset()
	if err := CmdCommit(&out, &errs, []string{"--no-agent"}); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); !strings.HasPrefix(m, "chore: update") {
		t.Fatalf("--no-agent should use the summary:\n%s", m)
	}

	// commit_agent: false disables the default entirely
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"commit_agent: false\n")
	testutil.WriteFile(t, st, "qux.go", "package x\n")
	if err := CmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); !strings.HasPrefix(m, "chore: update") {
		t.Fatalf("commit_agent: false should use the summary:\n%s", m)
	}

	// no agent configured → silent offline summary even with the default on
	st2 := testutil.SetupFiles(t)
	commit2 := testutil.GitInit(t, st2)
	commit2("baseline")
	testutil.WriteFile(t, st2, "x.go", "package x\n")
	out.Reset()
	errs.Reset()
	if err := CmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st2); !strings.HasPrefix(m, "chore: update") {
		t.Fatalf("agent-less repo should use the summary:\n%s", m)
	}
}
