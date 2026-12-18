package maintenance

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

// FEAT-046: spec build runs the build: list standalone.
func TestBuild(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out bytes.Buffer

	// unconfigured → friendly no-op
	if err := CmdBuild(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No build commands") {
		t.Fatalf("want the unconfigured message:\n%s", out.String())
	}

	// configured → runs and reports
	testutil.WriteFile(t, st, ".spec/config.yml", "build: [git status]\n")
	out.Reset()
	if err := CmdBuild(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "PASS  git status") {
		t.Fatalf("want PASS line:\n%s", out.String())
	}

	// failing build → non-zero
	testutil.WriteFile(t, st, ".spec/config.yml", "build: [git badcommand]\n")
	out.Reset()
	if err := CmdBuild(&out, io.Discard); err == nil {
		t.Fatal("failing build must exit non-zero")
	}
}
