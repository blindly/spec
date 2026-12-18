package cmdcheck

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestCheckReportsStructuredConfigErrors(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", `agents:
  audit:
    model: bad
`)
	var out bytes.Buffer
	err := CmdCheckScoped(&out, io.Discard, repo.CheckRepo)
	if err == nil {
		t.Fatalf("check accepted malformed structured config:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "FAIL") || !strings.Contains(out.String(), "unknown agents group") || !strings.Contains(out.String(), "config.yml:2") {
		t.Fatalf("check output lacks file/line structured error: %v\n%s", err, out.String())
	}
}
