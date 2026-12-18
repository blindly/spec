package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// FEAT-053: spec sync is the canonical generated-integration sync and
// refreshes hooks; spec skill sync remains the compatibility spelling.
func TestSpecSyncCommand(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st) // setupRepo ran before .git existed, so hooks start absent

	var out, errs bytes.Buffer
	if code := run([]string{"sync", "--force", "--quiet"}, &out, &errs); code != 0 {
		t.Fatalf("spec sync failed: %d\n%s", code, errs.String())
	}
	for _, h := range cmdskill.SpecHookScripts {
		if data, err := os.ReadFile(filepath.Join(st.Root, ".git", "hooks", h.Name)); err != nil ||
			!strings.Contains(string(data), cmdskill.SpecHookMarker) {
			t.Fatalf("%s hook not installed by spec sync: %v", h.Name, err)
		}
	}

	// Compatibility: the old scoped spelling still repairs hooks.
	prePush := filepath.Join(st.Root, ".git", "hooks", "pre-push")
	if err := os.Remove(prePush); err != nil {
		t.Fatal(err)
	}
	if err := cmdskill.CmdSkill(io.Discard, io.Discard, []string{"sync", "--quiet"}); err != nil {
		t.Fatalf("spec skill sync compatibility path: %v", err)
	}
	if _, err := os.Stat(prePush); err != nil {
		t.Fatalf("pre-push not repaired by compatibility spelling: %v", err)
	}

	if err := cmdskill.CmdSync(io.Discard, io.Discard, []string{"--global", "--quiet"}); err != nil {
		t.Fatalf("spec sync --global: %v", err)
	}
	if err := cmdskill.CmdSync(io.Discard, io.Discard, []string{"bogus"}); err == nil {
		t.Fatal("unknown sync argument must fail")
	}
}

// The installed trampolines depend on the hidden hook command remaining
// wired through the CLI dispatcher.
func TestHookCommandDispatches(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	if out, err := exec.Command("git", "-C", st.Root, "add", "foo.go").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	msg := filepath.Join(st.Root, "message")
	if err := os.WriteFile(msg, []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{"hook", "commit-msg", msg}, &out, &errs); code == 0 {
		t.Fatalf("hook dispatch unexpectedly passed: %d\n%s", code, errs.String())
	}
	if !strings.Contains(errs.String(), "Spec-Exempt") {
		t.Fatalf("dispatched commit-msg hook should explain refusal:\n%s", errs.String())
	}
}
