package maintenance

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

// FEAT-041: spec precheck runs the list standalone — the hook's entry point.
func TestPrecheck(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out bytes.Buffer

	// unconfigured → friendly no-op
	if err := CmdPrecheck(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No pre-commit checks") {
		t.Fatalf("want the unconfigured message:\n%s", out.String())
	}

	// failing check → non-zero
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_commit: [git badcommand]\n")
	out.Reset()
	if err := CmdPrecheck(&out, io.Discard); err == nil {
		t.Fatal("failing check must exit non-zero")
	}
}
