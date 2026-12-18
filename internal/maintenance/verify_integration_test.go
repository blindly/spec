package maintenance_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdgit"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/maintenance"
	"github.com/blindly/spec/internal/testutil"
)

func TestVerifyApplyRunsFullSuite(t *testing.T) {
	for _, noVerify := range []bool{false, true} {
		st := testutil.SetupFiles(t)
		const config = `verify:
  - command: sh check.sh fail
    paths: [unrelated/**]
  - command: sh check.sh after
    paths: [different.go]
`
		maintenance.TestAccessVerifyTestChecks(t, st, config)
		testutil.FakeApplyAgent(t, st, config)
		s, err := st.Create("feature", "apply", "# Apply\n\nConcrete feature text.\n", map[string][]string{"status": {"accepted"}, "covers": {"different.go"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("FAKE_IMPLEMENT", s.ID())
		var out bytes.Buffer
		err = cmdspec.CmdApply(strings.NewReader(""), &out, io.Discard, []string{s.ID()}, cmdspec.ApplyOpts{NoVerify: noVerify, NoReview: true})
		if noVerify {
			if err != nil {
				t.Fatalf("apply --no-verify: %v\n%s", err, &out)
			}
			maintenance.TestAccessAssertVerifyRan(t, st, "")
		} else {
			if err == nil {
				t.Fatalf("apply missed failing mapped check:\n%s", &out)
			}
			testutil.RequireText(t, out.String(), "verify failed")
			maintenance.TestAccessAssertVerifyRan(t, st, "fail\nafter\n")
		}
	}
}

func TestVerifyCommitAndPrecheckIsolation(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	maintenance.TestAccessVerifyTestChecks(t, st, `pre_commit: [sh check.sh pre]
verify:
  - command: sh check.sh fail
    paths: [unrelated/**]
  - command: sh check.sh after
    paths: [different.go]
`)
	commit("baseline")
	testutil.WriteFile(t, st, "different.go", "package test\n")
	if err := maintenance.CmdPrecheck(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	maintenance.TestAccessAssertVerifyRan(t, st, "pre\n")
	var out bytes.Buffer
	if err := cmdgit.CmdCommit(&out, io.Discard, []string{"--verify", "-m", "fix: verify gate"}); err == nil || !strings.Contains(err.Error(), "verify checks failed") {
		t.Fatalf("commit --verify must fail: %v\n%s", err, &out)
	}
	maintenance.TestAccessAssertVerifyRan(t, st, "pre\npre\nfail\nafter\n")
	if got := strings.TrimSpace(testutil.LastCommitMsg(t, st)); got != "baseline" {
		t.Fatalf("commit bypassed verify: %q", got)
	}
}
