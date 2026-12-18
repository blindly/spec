package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestCleanHelpCompletionAndTemplates(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"help", "clean"}, &out, io.Discard); code != 0 {
		t.Fatalf("help clean exited %d", code)
	}
	for _, want := range []string{"clean:", "agent_timeout", "Explicit only", "no prompt", "no inferred deletion targets", "no implicit shell"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("clean help missing %q:\n%s", want, &out)
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		out.Reset()
		if code := run([]string{"completion", shell}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), " clean ") {
			t.Errorf("%s completion missing clean (exit %d)", shell, code)
		}
	}
	for _, tmpl := range []string{config.GlobalConfigTemplate, config.RepoConfigTemplate} {
		if !strings.Contains(tmpl, "# clean: [") || !strings.Contains(tmpl, "runs only on explicit spec clean") ||
			strings.Contains(tmpl, "\nclean:") {
			t.Error("config template should document clean without enabling it")
		}
	}
}

func TestCleanExplicitOnly(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.FakeApplyAgent(t, st, "verify: [true]\npre_commit: [true]\nbuild: [true]\ndeploy: [true]\nclean: [rm artifact.tmp]\n")
	id := testutil.FeatureWithStatus(t, st, "Cleanup isolation", "accepted")
	t.Setenv("FAKE_IMPLEMENT", id)
	testutil.GitInit(t, st)("baseline")
	testutil.WriteFile(t, st, "artifact.tmp", "keep until explicit clean")
	testutil.WriteFile(t, st, "message.txt", "fix: keep generated state\n")

	for _, args := range [][]string{
		{"verify"}, {"precheck"}, {"build"}, {"deploy"}, {"apply", id, "--yes"},
		{"hook", "commit-msg", "message.txt"}, {"commit", "--verify", "-m", "fix: keep generated state"},
		{"clean", "--help"},
	} {
		var out, errs bytes.Buffer
		if code := run(args, &out, &errs); code != 0 {
			t.Fatalf("%v exited %d:\n%s\n%s", args, code, &out, &errs)
		}
		if _, err := os.Stat(filepath.Join(st.Root, "artifact.tmp")); err != nil {
			t.Fatalf("%v must not run cleanup: %v", args, err)
		}
	}
	if err := cmdskill.CmdHook(strings.NewReader(""), io.Discard, io.Discard, []string{"pre-push"}); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"clean", "--dry-run"}, io.Discard, io.Discard); code == 0 {
		t.Fatal("unsupported cleanup flags must be rejected")
	}
	if _, err := os.Stat(filepath.Join(st.Root, "artifact.tmp")); err != nil {
		t.Fatalf("pre-push and unsupported flags must not run cleanup: %v", err)
	}
}
