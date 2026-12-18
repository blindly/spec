package cmdgit

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

// FEAT-041: pre_commit: checks gate spec commit before staging.
func TestSpecCommitPrecheck(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	// failing check → aborts before anything is staged or committed
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_commit: [git badcommand]\n")
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	if err := CmdCommit(&out, &errs, []string{"-m", "fix: x"}); err == nil {
		t.Fatal("failing pre_commit check must abort the commit")
	}
	if m := testutil.LastCommitMsg(t, st); m == "fix: x" {
		t.Fatal("commit went through despite failing check")
	}
	// --no-check bypasses for one commit
	out.Reset()
	if err := CmdCommit(&out, &errs, []string{"-m", "fix: x", "--no-check"}); err != nil {
		t.Fatalf("--no-check should commit: %v\n%s", err, errs.String())
	}

	// passing checks run and the commit proceeds
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_commit: [git version]\n")
	testutil.WriteFile(t, st, "bar.go", "package x\n")
	out.Reset()
	if err := CmdCommit(&out, &errs, []string{"-m", "fix: y"}); err != nil {
		t.Fatalf("passing pre_commit check should commit: %v\n%s", err, errs.String())
	}
	if !strings.Contains(out.String(), "PASS  git version") {
		t.Fatalf("want check output:\n%s", out.String())
	}

	// --verify also runs the verify: list
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_commit: [git version]\nverify: [git badcommand]\n")
	testutil.WriteFile(t, st, "baz.go", "package x\n")
	if err := CmdCommit(&out, io.Discard, []string{"-m", "fix: z", "--verify"}); err == nil {
		t.Fatal("--verify with a failing verify cmd must abort")
	}
}
