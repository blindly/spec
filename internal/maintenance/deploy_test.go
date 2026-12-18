package maintenance

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

// FEAT-047: spec deploy runs deploy: as a pipeline — stops on first failure.
func TestDeploy(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out bytes.Buffer

	// unconfigured → friendly no-op
	if err := CmdDeploy(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No deploy commands") {
		t.Fatalf("want the unconfigured message:\n%s", out.String())
	}

	// step 1 fails → step 2 never runs (unlike runChecks)
	testutil.WriteFile(t, st, ".spec/config.yml",
		"deploy: [git badcommand, git status]\n")
	out.Reset()
	if err := CmdDeploy(&out, io.Discard); err == nil {
		t.Fatal("failing deploy must exit non-zero")
	}
	if strings.Contains(out.String(), "git status") {
		t.Fatalf("step 2 must not run after step 1 fails:\n%s", out.String())
	}
}
