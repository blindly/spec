package cmdskill

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func mustGitHooksDir(t *testing.T, root string) string {
	t.Helper()
	info, ok := ResolveGitHooksDir(root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	if info.Disabled {
		t.Fatalf("git hooks disabled by core.hooksPath=%s", info.Raw)
	}
	return info.Dir
}

func readRepoHook(t *testing.T, st spec.Store, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(st.Root, ".git", "hooks", name))
	if err != nil {
		t.Fatalf("read installed hook %s: %v", name, err)
	}
	return string(data)
}

// FEAT-054: .spec/hooks adds custom repo-owned hooks and sync copies them
// as generated output rather than linking or executing the working tree.
func TestRepoHooksInstallCustomHook(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st)
	payload := "#!/bin/sh\necho repo-hook >> hook-ran\n"
	testutil.WriteFile(t, st, ".spec/hooks/post-checkout", payload)

	if err := CmdSync(io.Discard, io.Discard, []string{"--quiet"}); err != nil {
		t.Fatalf("spec sync: %v", err)
	}
	if got := readRepoHook(t, st, "post-checkout"); got != payload {
		t.Fatalf("installed hook is not a byte-identical snapshot:\n%q", got)
	}
	installed := filepath.Join(st.Root, ".git", "hooks", "post-checkout")
	if fi, err := os.Stat(installed); err != nil || fi.Mode()&0o111 == 0 {
		if runtime.GOOS != "windows" {
			t.Fatalf("installed hook not executable: mode %v err %v", fi.Mode(), err)
		}
	}
	if got := SpecHooksSummary(st.Root); !strings.Contains(got, "post-checkout: installed (repo)") {
		t.Fatalf("status omits repo hook/source: %q", got)
	}
	if data, err := os.Lstat(installed); err != nil || data.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("installed hook must be a copy, not a symlink: %v mode %v", err, data.Mode())
	}
}

// TASK-033: --no-hooks performs the repo sync minus git-hook writes;
// plain sync still installs the resolved hook set.
func TestSyncNoHooksSkipsHookWrites(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st)
	if err := CmdSync(io.Discard, io.Discard, []string{"--quiet", "--no-hooks"}); err != nil {
		t.Fatalf("spec sync --no-hooks: %v", err)
	}
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push"} {
		if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", name)); !os.IsNotExist(err) {
			t.Fatalf("--no-hooks installed %s", name)
		}
	}
	if err := CmdSync(io.Discard, io.Discard, []string{"--quiet"}); err != nil {
		t.Fatalf("spec sync: %v", err)
	}
	if got := readRepoHook(t, st, "pre-push"); got != PrePushHook {
		t.Fatal("plain sync should still install the built-in hooks")
	}
}

// FEAT-054: editing the committed source makes the generated copy outdated;
// sync refreshes it. Removing a custom-only source removes only the exact
// generated copy, while a locally modified copy is left alone.
func TestRepoHookRefreshAndRemoval(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st)
	source := filepath.Join(st.Root, ".spec", "hooks", "post-checkout")
	installed := filepath.Join(st.Root, ".git", "hooks", "post-checkout")
	testutil.WriteFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho one\n")
	ensureSpecHooks(st.Root, io.Discard)

	testutil.WriteFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho two\n")
	hooksDir := mustGitHooksDir(t, st.Root)
	hooks, _ := ResolveSpecHooks(st.Root)
	manifest := LoadSpecHookManifest(hooksDir)
	var hook resolvedSpecHook
	for _, h := range hooks {
		if h.Name == "post-checkout" {
			hook = h
		}
	}
	if got := HookFileState(hooksDir, "post-checkout", hook.Payload, manifest.Hooks); got != "outdated" {
		t.Fatalf("changed source should make installed copy outdated, got %q", got)
	}
	ensureSpecHooks(st.Root, io.Discard)
	if got := readRepoHook(t, st, "post-checkout"); !strings.Contains(got, "two") {
		t.Fatalf("changed source not refreshed:\n%q", got)
	}

	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	ensureSpecHooks(st.Root, io.Discard)
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Fatalf("exact generated copy should be removed, stat err=%v", err)
	}

	// A locally modified generated copy is no longer byte-identical output:
	// removal must not destroy it.
	testutil.WriteFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho three\n")
	ensureSpecHooks(st.Root, io.Discard)
	if err := os.WriteFile(installed, []byte("#!/bin/sh\necho local edit\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	ensureSpecHooks(st.Root, io.Discard)
	if got := readRepoHook(t, st, "post-checkout"); !strings.Contains(got, "local edit") {
		t.Fatalf("modified generated copy removed or changed:\n%q", got)
	}
}

func TestNullHooksPathRecognition(t *testing.T) {
	tests := []struct {
		raw  string
		goos string
		want bool
	}{
		{"/dev/null", "linux", true},
		{"/dev/null/", "linux", true},
		{"dev/null", "linux", false},
		{"nul", "linux", false},
		{"/dev/null", "windows", true},
		{`\\.\NUL`, "windows", true},
		{`\\?\nul`, "windows", true},
		{"NUL", "windows", true},
		{`C:\dev\NUL`, "windows", true},
		{"dev/null", "windows", false},
		{`C:\dev\null`, "windows", false},
	}
	for _, tt := range tests {
		if got := nullHooksPath(tt.raw, tt.goos); got != tt.want {
			t.Errorf("nullHooksPath(%q, %q) = %v, want %v", tt.raw, tt.goos, got, tt.want)
		}
	}
}

func TestPersistentNullHooksPathDisablesHookInstall(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st)
	if out, err := exec.Command("git", "-C", st.Root, "config", "core.hooksPath", "/dev/null").CombinedOutput(); err != nil {
		t.Fatalf("git config core.hooksPath: %v\n%s", err, out)
	}

	var out bytes.Buffer
	ensureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "git hooks disabled by core.hooksPath=/dev/null") {
		t.Fatalf("persistent disabled hooks not narrated: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(st.Root, "dev")); !os.IsNotExist(err) {
		t.Fatalf("persistent null hooks path created repo-local dev directory: %v", err)
	}
}

// A relative dev/null hooks path is unusual but valid configuration; only
// the absolute/documented null-device forms mean hooks are disabled.
func TestRelativeDevNullHooksPathIsNotDisabled(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st)
	if out, err := exec.Command("git", "-C", st.Root, "config", "core.hooksPath", "dev/null").CombinedOutput(); err != nil {
		t.Fatalf("git config core.hooksPath: %v\n%s", err, out)
	}

	var out bytes.Buffer
	ensureSpecHooks(st.Root, &out)
	if strings.Contains(out.String(), "hooks disabled") {
		t.Fatalf("relative dev/null treated as disabled: %q", out.String())
	}
	if strings.Contains(out.String(), "accidental spec-generated hook output") {
		t.Fatalf("active relative hooks path misreported as accidental output: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(st.Root, "dev", "null", "pre-push")); err != nil {
		t.Fatalf("relative hooks path not used: %v", err)
	}
}
