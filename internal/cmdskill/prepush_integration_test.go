package cmdskill_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// FEAT-036: status reports hook state; check warns when unenforced.
func TestPrePushHookReporting(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	hooksDir := cmdskill.TestAccessMustGitHooksDir(t, st.Root)

	var out bytes.Buffer
	cmdreport.CmdStatus(&out, io.Discard)
	for _, want := range []string{"pre-push: missing", "commit-msg: missing"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("status should report %q:\n%s", want, out.String())
		}
	}
	var check bytes.Buffer
	cmdcheck.CmdCheck(&check, io.Discard)
	for _, want := range []string{"WARN  pre-push hook missing", "WARN  commit-msg hook missing"} {
		if !strings.Contains(check.String(), want) {
			t.Fatalf("check should warn %q:\n%s", want, check.String())
		}
	}

	cmdskill.TestAccessEnsureSpecHooks(st.Root, io.Discard)
	out.Reset()
	cmdreport.CmdStatus(&out, io.Discard)
	if !strings.Contains(out.String(), "pre-push: installed") ||
		!strings.Contains(out.String(), "commit-msg: installed") {
		t.Fatalf("status should report both hooks installed:\n%s", out.String())
	}
	check.Reset()
	if err := cmdcheck.CmdCheck(&check, io.Discard); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(check.String(), "hook") {
		t.Fatalf("installed hooks should not warn:\n%s", check.String())
	}

	hook := filepath.Join(hooksDir, "pre-push")
	os.WriteFile(hook, []byte(cmdskill.SpecHookMarker+"\n# old\n"), 0o755)
	if got := cmdskill.SpecHooksSummary(st.Root); !strings.Contains(got, "pre-push: outdated") {
		t.Fatalf("stale hook reports %q", got)
	}
	_ = os.Remove(filepath.Join(hooksDir, cmdskill.TestAccessSpecHookManifestFile))
	os.WriteFile(hook, []byte("#!/bin/sh\n# mine\n"), 0o755)
	if got := cmdskill.SpecHooksSummary(st.Root); !strings.Contains(got, "pre-push: unmanaged") {
		t.Fatalf("unmanaged hook reports %q", got)
	}
}
