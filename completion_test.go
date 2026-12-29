package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmddoc"
	"github.com/blindly/spec/internal/cmdhelp"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// FEAT-028: spec <cmd> --help / spec help <cmd> print that command's block.
func TestCommandHelp(t *testing.T) {
	st := repofixture.Setup(t)
	_ = st
	for _, args := range [][]string{
		{"skill", "--help"},
		{"skill", "-h"},
		{"help", "skill"},
	} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		for _, want := range []string{"spec skill", "use|unuse", "--global"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("%v: help missing %q:\n%s", args, want, out.String())
			}
		}
	}
}

// FEAT-028: full help still works; every dispatchable command has a doc
// block; unknown commands still error.
func TestCommandHelpCoverage(t *testing.T) {
	for name := range commands {
		if _, ok := cmddoc.CommandDocByName[name]; !ok {
			t.Fatalf("command %q has no help block", name)
		}
	}
	var out bytes.Buffer
	if code := run([]string{"help"}, &out, io.Discard); code != 0 {
		t.Fatalf("spec help: exit %d", code)
	}
	for _, want := range []string{"spec init", "spec skill", "spec completion"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("full help missing %q", want)
		}
	}
	// Full help shares the usage blocks but omits command-only details.
	for _, doc := range cmddoc.CommandDocs {
		if !strings.Contains(out.String(), doc.Block) {
			t.Fatalf("full help missing block for %q", doc.Name)
		}
		if !strings.HasPrefix(cmddoc.CommandDocByName[doc.Name], doc.Block) {
			t.Fatalf("command help missing shared block for %q", doc.Name)
		}
	}
	var errOut bytes.Buffer
	if code := run([]string{"frobnicate", "--help"}, io.Discard, &errOut); code == 0 {
		t.Fatal("unknown command --help should fail")
	}
	if !strings.Contains(errOut.String(), "unknown command") {
		t.Fatalf("expected unknown-command error:\n%s", errOut.String())
	}
	// --help reaches the doc, not the command's arg parser
	out.Reset()
	if code := run([]string{"skill", "use", "--help"}, &out, io.Discard); code != 0 {
		t.Fatalf("subcommand --help: exit %d", code)
	}
	if !strings.Contains(out.String(), "spec skill") {
		t.Fatalf("expected skill help:\n%s", out.String())
	}
}

func TestFullHelpIsGeneric(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 1 || errOut.Len() > 0 {
		t.Fatalf("bare spec: exit %d, stderr %q", code, errOut.String())
	}
	bare := out.String()
	for _, want := range []string{
		"spec — offline specification management", "Usage:", "spec init",
		"spec new", "spec help config", "spec config keys", "spec help writing",
	} {
		if !strings.Contains(bare, want) {
			t.Errorf("full help missing %q", want)
		}
	}
	lower := strings.ToLower(bare)
	for name := range agent.KnownAdapters {
		if regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(lower) {
			t.Errorf("full help names adapter %q", name)
		}
	}
	for _, unwanted := range []string{"harness", "sandbox", "trust", "gpt-", "swe-"} {
		if strings.Contains(lower, unwanted) {
			t.Errorf("full help contains %q", unwanted)
		}
	}
	for _, arg := range []string{"help", "--help", "-h"} {
		out.Reset()
		errOut.Reset()
		if code := run([]string{arg}, &out, &errOut); code != 0 || errOut.Len() > 0 {
			t.Errorf("spec %s: exit %d, stderr %q", arg, code, errOut.String())
		}
		if out.String() != bare {
			t.Errorf("spec %s does not print the same help as bare spec", arg)
		}
	}
}

func TestCommandHelpIncludesTargetedDetails(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"config", []string{"spec config suggest", "local Freehand catalog", "Devin account",
			"Claude and Freehand support structured model and effort", "harness: freehand"}},
		{"check", []string{"spec check [--repo|--global]", "Model warnings use the local Freehand catalog"}},
	} {
		for _, args := range [][]string{{"help", tc.name}, {tc.name, "--help"}} {
			var out, errOut bytes.Buffer
			if code := run(args, &out, &errOut); code != 0 || errOut.Len() > 0 {
				t.Fatalf("%v: exit %d, stderr %q", args, code, errOut.String())
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("%v: help missing %q", args, want)
				}
			}
		}
	}
}

func TestDoneHelpAndUsage(t *testing.T) {
	const usage = "spec done [--verify] [--result <text>] <id>..."
	for _, args := range [][]string{{"done", "--help"}, {"help", "done"}} {
		var out bytes.Buffer
		if code := run(args, &out, io.Discard); code != 0 {
			t.Fatalf("%v: exit %d", args, code)
		}
		testutil.RequireText(t, out.String(), usage, "tasks or features", "all configured checks", "## Outcome")
	}
	var errOut bytes.Buffer
	if code := run([]string{"done"}, io.Discard, &errOut); code == 0 {
		t.Fatal("done without IDs succeeded")
	}
	testutil.RequireText(t, errOut.String(), "usage: "+usage, "task or feature IDs")
}

// FEAT-029: each shell's script generates and embeds command + sub lists.
func TestCompletionScripts(t *testing.T) {
	for _, tc := range []struct {
		shell   string
		markers []string
	}{
		{"bash", []string{"complete -", "spec __complete skill", "--global"}},
		{"zsh", []string{"#compdef spec", "spec __complete skill", "compadd"}},
		{"fish", []string{"complete -c spec", "spec __complete spec-id", "use unuse adopt"}},
	} {
		var out bytes.Buffer
		if err := cmdhelp.CmdCompletion(&out, io.Discard, []string{tc.shell}); err != nil {
			t.Fatalf("%s: %v", tc.shell, err)
		}
		for _, m := range tc.markers {
			if !strings.Contains(out.String(), m) {
				t.Fatalf("%s script missing %q", tc.shell, m)
			}
		}
	}
	var errOut bytes.Buffer
	if err := cmdhelp.CmdCompletion(io.Discard, &errOut, []string{"tcsh"}); err == nil {
		t.Fatal("unknown shell should error")
	}
}

// FEAT-029: dynamic kinds resolve repo state; static kinds always work.
func TestCompleteCandidates(t *testing.T) {
	st := repofixture.Setup(t)
	if _, err := st.Create("feature", "Widget spec", "# x\n", nil); err != nil {
		t.Fatal(err)
	}
	var ids bytes.Buffer
	cmdhelp.CmdCompleteKinds(&ids, []string{"spec-id"})
	if !strings.Contains(ids.String(), "FEAT-001") {
		t.Fatalf("spec-id candidates missing FEAT-001:\n%s", ids.String())
	}
	var out bytes.Buffer
	cmdhelp.CmdCompleteKinds(&out, []string{"shell"})
	if out.String() != "bash\nzsh\nfish\n" {
		t.Fatalf("shell candidates: %q", out.String())
	}
	out.Reset()
	cmdhelp.CmdCompleteKinds(&out, []string{"skill"})
	if !strings.Contains(out.String(), "spec") {
		t.Fatalf("skill candidates missing built-in:\n%s", out.String())
	}
	out.Reset()
	cmdhelp.CmdCompleteKinds(&out, []string{"persona-or-none"})
	if !strings.Contains(out.String(), "none") {
		t.Fatalf("persona-or-none missing none:\n%s", out.String())
	}
	// every commands-map command has a table entry
	for name := range commands {
		if _, ok := cmdhelp.CompletionTable[name]; !ok {
			t.Fatalf("command %q missing from completionTable", name)
		}
	}
}

// FEAT-029: repo-free — dynamic kinds degrade silently, static still work.
func TestCompleteOutsideRepo(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	defer func() { os.Chdir(old) }()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmdhelp.CmdCompleteKinds(&out, []string{"spec-id"})
	if out.String() != "" {
		t.Fatalf("spec-id outside a repo should be empty, got %q", out.String())
	}
	cmdhelp.CmdCompleteKinds(&out, []string{"shell"})
	if out.String() == "" {
		t.Fatal("static kinds should work outside a repo")
	}
}

// spec completion <shell> --install writes to the shell's user dir.
func TestCompletionInstall(t *testing.T) {
	dir := t.TempDir()
	testutil.SetHome(t, dir)
	var out bytes.Buffer
	if err := cmdhelp.CmdCompletion(&out, io.Discard, []string{"fish", "--install"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, ".config", "fish", "completions", "spec.fish")
	data, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(data), "complete -c spec") {
		t.Fatalf("script not installed: %v", err)
	}
	if !strings.Contains(out.String(), p) {
		t.Fatalf("install should report the path, got %q", out.String())
	}
}
