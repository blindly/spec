package maintenance

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdconfig"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/testutil"
)

// FEAT-088: an unconfigured clean is a no-op, not stack-based cleanup.
func TestCleanUnconfigured(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, "node_modules/artifact", "keep")
	var out, errs bytes.Buffer
	if code := cli.ExitStatus(CmdCleanArgs(nil, &out, &errs), &errs); code != 0 {
		t.Fatalf("clean exited %d: %s", code, &errs)
	}
	if !strings.Contains(out.String(), "No cleanup commands configured") || !strings.Contains(out.String(), "clean:") {
		t.Fatalf("missing no-op guidance: %s", &out)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "node_modules", "artifact")); err != nil {
		t.Fatal(err)
	}
}

func TestCleanConfigured(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX cleanup commands")
	}
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, "generated files/cache.tmp", "generated")
	testutil.WriteFile(t, st, "nested/cwd", "")
	if err := os.Chdir(filepath.Join(st.Root, "nested")); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	// Like build, clean rejects malformed argv before running any entry.
	testutil.WriteFile(t, st, ".spec/config.yml", "clean: [rm 'generated files/cache.tmp', rmdir 'generated files]\n")
	if code := cli.ExitStatus(CmdCleanArgs(nil, &out, &errs), &errs); code == 0 || out.Len() != 0 ||
		!strings.Contains(errs.String(), "unterminated single quote") {
		t.Fatalf("expected malformed quoting to stop cleanup, got exit %d:\n%s\n%s", code, &out, &errs)
	}

	out.Reset()
	errs.Reset()
	testutil.WriteFile(t, st, ".spec/config.yml", "clean: [rm 'generated files/cache.tmp', rmdir 'generated files']\n")
	if code := cli.ExitStatus(CmdCleanArgs(nil, &out, &errs), &errs); code != 0 {
		t.Fatalf("clean exited %d:\n%s\n%s", code, &out, &errs)
	}
	want := "── rm 'generated files/cache.tmp'\nPASS  rm 'generated files/cache.tmp'\n" +
		"── rmdir 'generated files'\nPASS  rmdir 'generated files'\nCleanup complete.\n"
	if out.String() != want {
		t.Fatalf("unexpected cleanup output:\n%s", &out)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "generated files")); !os.IsNotExist(err) {
		t.Fatalf("expected the directory to be removed from the repo root, stat error: %v", err)
	}
}

func TestCleanContinuesAfterFailureAndTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX cleanup commands")
	}
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, "artifact.tmp", "generated")
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_timeout: 1\nclean: [false, sleep 5, rm artifact.tmp]\n")
	var out, errs bytes.Buffer
	if code := cli.ExitStatus(CmdCleanArgs(nil, &out, &errs), &errs); code == 0 {
		t.Fatal("expected non-zero exit after cleanup failures")
	}
	for _, want := range []string{"FAIL  false (exit status 1)", "FAIL  sleep 5 (timed out after 1s)", "PASS  rm artifact.tmp"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in output:\n%s", want, &out)
		}
	}
	if !strings.Contains(errs.String(), "2 cleanup command(s) failed") || strings.Contains(out.String(), "Cleanup complete.") {
		t.Errorf("unexpected failure summary:\n%s\n%s", &out, &errs)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "artifact.tmp")); !os.IsNotExist(err) {
		t.Fatalf("expected cleanup to continue after failures, stat error: %v", err)
	}
}

func TestCleanConfigPrecedence(t *testing.T) {
	st := testutil.SetupFiles(t)
	global := config.GlobalConfigPath()
	if err := os.MkdirAll(filepath.Dir(global), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(global, []byte("clean: [make global-clean, make other-clean]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := cli.ExitStatus(cmdconfig.CmdConfig(&out, &errs, []string{"keys"}), &errs); code != 0 {
		t.Fatalf("config keys exited %d: %s", code, &errs)
	}
	if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "clean global+repo cleanup commands") {
		t.Fatalf("missing global+repo registration:\n%s", &out)
	}
	for _, tc := range []struct{ config, want string }{
		{"version: 1\n", "[make global-clean, make other-clean]"},
		{"clean: [make repo-clean]\n", "[make repo-clean]"},
		{"clean: []\n", "[]"},
	} {
		testutil.WriteFile(t, st, ".spec/config.yml", tc.config)
		out.Reset()
		if code := cli.ExitStatus(cmdconfig.CmdConfig(&out, &errs, []string{}), &errs); code != 0 || !strings.Contains(out.String(), "\nclean: "+tc.want+"\n") {
			t.Errorf("with %q, want clean: %s; got exit %d:\n%s\n%s", tc.config, tc.want, code, &out, &errs)
		}
	}
	out.Reset()
	if code := cli.ExitStatus(CmdCleanArgs(nil, &out, &errs), &errs); code != 0 || !strings.Contains(out.String(), "No cleanup commands configured") {
		t.Fatalf("empty repo list should disable global cleanup, got exit %d:\n%s\n%s", code, &out, &errs)
	}
}

func TestCleanPlainArgvAndExplicitShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX cleanup commands")
	}
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, "artifact.tmp", "generated")
	testutil.WriteFile(t, st, ".spec/config.yml", `clean: [printf '%s\n' 'two words' *.tmp > redirected, sh -c 'rm ./*.tmp']`+"\n")
	var out, errs bytes.Buffer
	if code := cli.ExitStatus(CmdCleanArgs(nil, &out, &errs), &errs); code != 0 {
		t.Fatalf("clean exited %d:\n%s\n%s", code, &out, &errs)
	}
	if !strings.Contains(out.String(), "\ntwo words\n*.tmp\n>\nredirected\n") {
		t.Errorf("expected shell metacharacters to be passed as literal argv:\n%s", &out)
	}
	for _, path := range []string{"redirected", "artifact.tmp"} {
		if _, err := os.Stat(filepath.Join(st.Root, path)); !os.IsNotExist(err) {
			t.Errorf("expected %s to be absent, stat error: %v", path, err)
		}
	}
}
