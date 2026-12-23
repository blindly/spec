package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
)

func TestBlockConfigListsInCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell fixture")
	}
	st := testutil.SetupFiles(t)
	const command = `sh -c 'touch audit-ran; echo "checked # local"'`
	testutil.WriteAgentConfigs(t, st, "audit: # health checks\n  - "+command+" # comment\n", "audit:\n  - sh -c 'exit 99'\n")
	marker := filepath.Join(st.Root, "audit-ran")
	for _, tc := range []struct{ cmd, want string }{
		{"config", "audit: [" + command + "]"},
		{"audit", "PASS  " + command},
	} {
		var out, errs bytes.Buffer
		if code := run([]string{tc.cmd}, &out, &errs); code != 0 || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%s exited %d:\n%s\n%s", tc.cmd, code, &out, &errs)
		}
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("block-configured audit didn't run: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	const secret = "private-diagnostic-test-value"
	testutil.WriteAgentConfigs(t, st, "audit:\n  - "+command+"\n  - command: "+secret+"\n", "")
	for _, cmd := range []string{"config", "audit", "validate"} {
		var out, errs bytes.Buffer
		if code := run([]string{cmd}, &out, &errs); code == 0 || out.Len() != 0 ||
			!strings.Contains(errs.String(), config.RepoConfigPath(st.Root)+":3: audit:") || strings.Contains(errs.String(), secret) {
			t.Fatalf("%s exited %d:\n%s\n%s", cmd, code, &out, &errs)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("an earlier audit entry ran: %v", err)
	}
}
