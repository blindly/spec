package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeCommitAgent installs an agent_cmd that saves its prompt and
// replies with the canned message.
func fakeCommitAgent(t *testing.T, st Store, output string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte(output), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	return promptFile
}

// FEAT-038: --agent asks the configured agent for the message and,
// on uncovered commits, an honest Spec-Exempt reason.
func TestSpecCommitAgent(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	// agent emits a message carrying its own exemption → kept verbatim
	promptFile := fakeCommitAgent(t, st,
		"fix empty-config panic\n\nSpec-Exempt: restores REQ-017 documented behavior\n")
	writeFile(t, st, "foo.go", "package x\n")
	if err := cmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); !strings.Contains(m, "fix empty-config panic") ||
		!strings.Contains(m, "Spec-Exempt: restores REQ-017 documented behavior") ||
		strings.Contains(m, "spec auto-commit") {
		t.Fatalf("want agent message verbatim:\n%s", m)
	}
	prompt, _ := os.ReadFile(promptFile)
	if !strings.Contains(string(prompt), "foo.go") ||
		!strings.Contains(string(prompt), "No spec under specs/") {
		t.Fatalf("prompt should carry the staged files and coverage state:\n%s", prompt)
	}

	// agent emits an unattested message on an uncovered commit → the
	// commit lands but warns the push will fail; spec doesn't stamp it
	fakeCommitAgent(t, st, "add experimental flag\n")
	writeFile(t, st, "bar.go", "package x\n")
	errs.Reset()
	if err := cmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); !strings.Contains(m, "add experimental flag") ||
		strings.Contains(m, "Spec-Exempt") {
		t.Fatalf("want agent message, no rubber stamp:\n%s", m)
	}
	if !strings.Contains(errs.String(), "pre-push") {
		t.Fatalf("want push-block warning:\n%s", errs.String())
	}
	// an agent fix: prefix attests on its own — no trailer appended
	fakeCommitAgent(t, st, "fix: flaky test teardown\n")
	writeFile(t, st, "test.go", "package x\n")
	errs.Reset()
	if err := cmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); strings.Contains(m, "Spec-Exempt") {
		t.Fatalf("fix: prefix attests without a trailer:\n%s", m)
	}
	if errs.String() != "" {
		t.Fatalf("fix: prefix should commit silently:\n%s", errs.String())
	}

	// -m beats --agent, noted on stderr
	writeFile(t, st, "baz.go", "package x\n")
	errs.Reset()
	if err := cmdCommit(&out, &errs, []string{"--agent", "-m", "explicit", "--exempt", "ok"}); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); !strings.HasPrefix(m, "explicit") {
		t.Fatalf("want explicit message:\n%s", m)
	}
	if !strings.Contains(errs.String(), "--agent ignored") {
		t.Fatalf("want ignored note:\n%s", errs.String())
	}

	// covered commit + --agent: agent message used, no trailer
	fakeCommitAgent(t, st, "add FEAT-009 spec\n")
	writeFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	writeFile(t, st, "more.go", "package x\n")
	if err := cmdCommit(&out, &errs, []string{"--agent"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lastCommitMsg(t, st), "Spec-Exempt") {
		t.Fatal("spec-covered commit should not attest")
	}
}

// FEAT-038: --agent without a configured agent fails visibly.
func TestSpecCommitAgentUnconfigured(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	writeFile(t, st, "foo.go", "package x\n")
	err := cmdCommit(io.Discard, io.Discard, []string{"--agent"})
	if err == nil || !strings.Contains(err.Error(), "configured agent") {
		t.Fatalf("want configured-agent error: %v", err)
	}
}

// FEAT-038: a configured agent writes the message by default;
// --no-agent opts a single commit back to the offline summary, and
// commit_agent: false disables the default entirely.
func TestSpecCommitAgentDefault(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	promptFile := fakeCommitAgent(t, st, "fix: handle nil map\n")

	// bare commit uses the configured agent by default
	writeFile(t, st, "foo.go", "package x\n")
	if err := cmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); !strings.Contains(m, "fix: handle nil map") {
		t.Fatalf("want agent message by default:\n%s", m)
	}
	if prompt, _ := os.ReadFile(promptFile); len(prompt) == 0 {
		t.Fatal("agent was not invoked")
	}

	// --no-agent falls back to the offline summary
	writeFile(t, st, "bar.go", "package x\n")
	errs.Reset()
	if err := cmdCommit(&out, &errs, []string{"--no-agent"}); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); !strings.HasPrefix(m, "chore: update") {
		t.Fatalf("--no-agent should use the summary:\n%s", m)
	}

	// commit_agent: false disables the default entirely
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	writeFile(t, st, ".spec/config.yml", string(cfg)+"commit_agent: false\n")
	writeFile(t, st, "qux.go", "package x\n")
	if err := cmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); !strings.HasPrefix(m, "chore: update") {
		t.Fatalf("commit_agent: false should use the summary:\n%s", m)
	}

	// no agent configured → silent offline summary even with the default on
	st2 := setupRepo(t)
	commit2 := gitInit(t, st2)
	commit2("baseline")
	writeFile(t, st2, "x.go", "package x\n")
	out.Reset()
	errs.Reset()
	if err := cmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st2); !strings.HasPrefix(m, "chore: update") {
		t.Fatalf("agent-less repo should use the summary:\n%s", m)
	}
}
