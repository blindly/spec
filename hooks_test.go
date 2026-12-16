package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mustGitHooksDir(t *testing.T, root string) string {
	t.Helper()
	info, ok := resolveGitHooksDir(root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	if info.Disabled {
		t.Fatalf("git hooks disabled by core.hooksPath=%s", info.Raw)
	}
	return info.Dir
}

func readRepoHook(t *testing.T, st Store, name string) string {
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
	st := setupRepo(t)
	gitInit(t, st)
	payload := "#!/bin/sh\necho repo-hook >> hook-ran\n"
	writeFile(t, st, ".spec/hooks/post-checkout", payload)

	if err := cmdSync(io.Discard, io.Discard, []string{"--quiet"}); err != nil {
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
	if got := specHooksSummary(st.Root); !strings.Contains(got, "post-checkout: installed (repo)") {
		t.Fatalf("status omits repo hook/source: %q", got)
	}
	if data, err := os.Lstat(installed); err != nil || data.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("installed hook must be a copy, not a symlink: %v mode %v", err, data.Mode())
	}
}

// TASK-033: --no-hooks performs the repo sync minus git-hook writes;
// plain sync still installs the resolved hook set.
func TestSyncNoHooksSkipsHookWrites(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	if err := cmdSync(io.Discard, io.Discard, []string{"--quiet", "--no-hooks"}); err != nil {
		t.Fatalf("spec sync --no-hooks: %v", err)
	}
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push"} {
		if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", name)); !os.IsNotExist(err) {
			t.Fatalf("--no-hooks installed %s", name)
		}
	}
	if err := cmdSync(io.Discard, io.Discard, []string{"--quiet"}); err != nil {
		t.Fatalf("spec sync: %v", err)
	}
	if got := readRepoHook(t, st, "pre-push"); got != prePushHook {
		t.Fatal("plain sync should still install the built-in hooks")
	}
}

// FEAT-054: a same-named repo hook replaces a built-in wholesale; removing
// the override restores the embedded default on the next sync.
func TestRepoHookOverridesAndRestoresBuiltIn(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	custom := "#!/bin/sh\necho custom pre-push\n"
	writeFile(t, st, ".spec/hooks/pre-push", custom)

	ensureSpecHooks(st.Root, io.Discard)
	if got := readRepoHook(t, st, "pre-push"); got != custom {
		t.Fatalf("override not installed:\n%q", got)
	}
	if strings.Contains(readRepoHook(t, st, "pre-push"), "spec hook pre-push") {
		t.Fatal("repo override must replace, not chain, the built-in trampoline")
	}
	var check bytes.Buffer
	_ = cmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "without invoking 'spec hook pre-push'") {
		t.Fatalf("check should warn that the override drops coverage:\n%s", check.String())
	}

	if err := os.Remove(filepath.Join(st.Root, ".spec", "hooks", "pre-push")); err != nil {
		t.Fatal(err)
	}
	ensureSpecHooks(st.Root, io.Discard)
	if got := readRepoHook(t, st, "pre-push"); got != prePushHook {
		t.Fatalf("built-in pre-push not restored after override removal:\n%q", got)
	}
}

// FEAT-054: a foreign hook wins the first ownership conflict even when the
// repo later adds a same-named source; spec reports instead of clobbering.
func TestRepoHookDoesNotClobberForeignHook(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	foreign := "#!/bin/sh\necho foreign\n"
	installed := filepath.Join(st.Root, ".git", "hooks", "post-checkout")
	if err := os.WriteFile(installed, []byte(foreign), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho repo\n")

	var out bytes.Buffer
	ensureSpecHooks(st.Root, &out)
	if got := readRepoHook(t, st, "post-checkout"); got != foreign {
		t.Fatalf("foreign hook clobbered:\n%q", got)
	}
	if !strings.Contains(out.String(), "unmanaged post-checkout hook") {
		t.Fatalf("foreign hook not narrated: %q", out.String())
	}
	if got := specHooksSummary(st.Root); !strings.Contains(got, "post-checkout: unmanaged (repo)") {
		t.Fatalf("foreign repo hook misreported: %q", got)
	}
	var check bytes.Buffer
	_ = cmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "WARN  post-checkout hook unmanaged") {
		t.Fatalf("check should report the unmanaged repo hook:\n%s", check.String())
	}
}

// FEAT-054: editing the committed source makes the generated copy outdated;
// sync refreshes it. Removing a custom-only source removes only the exact
// generated copy, while a locally modified copy is left alone.
func TestRepoHookRefreshAndRemoval(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	source := filepath.Join(st.Root, ".spec", "hooks", "post-checkout")
	installed := filepath.Join(st.Root, ".git", "hooks", "post-checkout")
	writeFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho one\n")
	ensureSpecHooks(st.Root, io.Discard)

	writeFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho two\n")
	hooksDir := mustGitHooksDir(t, st.Root)
	hooks, _ := resolveSpecHooks(st.Root)
	manifest := loadSpecHookManifest(hooksDir)
	var hook resolvedSpecHook
	for _, h := range hooks {
		if h.name == "post-checkout" {
			hook = h
		}
	}
	if got := hookFileState(hooksDir, "post-checkout", hook.payload, manifest.Hooks); got != "outdated" {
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
	writeFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho three\n")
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

// FEAT-054: invalid filenames are ignored with warnings; unknown but
// hook-shaped names install for forward compatibility and check warns.
func TestRepoHookNamesValidated(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	writeFile(t, st, ".spec/hooks/README.md", "# docs\n")
	writeFile(t, st, ".spec/hooks/prepush", "#!/bin/sh\nexit 0\n")

	var syncOut bytes.Buffer
	ensureSpecHooks(st.Root, &syncOut)
	if !strings.Contains(syncOut.String(), ".spec/hooks/README.md ignored") {
		t.Fatalf("invalid hook filename not narrated: %q", syncOut.String())
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", "README.md")); !os.IsNotExist(err) {
		t.Fatalf("invalid hook filename installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", "prepush")); err != nil {
		t.Fatalf("well-formed unknown hook should install for forward compatibility: %v", err)
	}

	var check bytes.Buffer
	_ = cmdCheck(&check, io.Discard)
	for _, want := range []string{".spec/hooks/README.md ignored", ".spec/hooks/prepush is not a recognized git hook name"} {
		if !strings.Contains(check.String(), want) {
			t.Fatalf("check missing %q:\n%s", want, check.String())
		}
	}
}

// FEAT-054: .spec/hooks is source, not generated output. If a user points
// core.hooksPath there anyway, sync refuses to turn the source directory
// into its own install target.
func TestRepoHookSourceDirIsNotInstallTarget(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	payload := "#!/bin/sh\necho source\n"
	writeFile(t, st, ".spec/hooks/post-checkout", payload)
	if out, err := exec.Command("git", "-C", st.Root, "config", "core.hooksPath", ".spec/hooks").CombinedOutput(); err != nil {
		t.Fatalf("git config core.hooksPath: %v\n%s", err, out)
	}

	var out bytes.Buffer
	ensureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "does not install generated hooks into the repo source dir") {
		t.Fatalf("source-dir collision not narrated: %q", out.String())
	}
	data, err := os.ReadFile(filepath.Join(st.Root, ".spec", "hooks", "post-checkout"))
	if err != nil || string(data) != payload {
		t.Fatalf("source hook modified: %v\n%q", err, data)
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "hooks", specHookManifestFile)); !os.IsNotExist(err) {
		t.Fatalf("manifest written into source dir: %v", err)
	}
	if got := specHooksSummary(st.Root); !strings.Contains(got, "generated hook installs disabled") {
		t.Fatalf("status does not report source-dir collision: %q", got)
	}
	var check bytes.Buffer
	_ = cmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "git hooks dir is .spec/hooks") {
		t.Fatalf("check does not report source-dir collision:\n%s", check.String())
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

// A transient core.hooksPath=/dev/null override must disable hook install
// cleanly instead of being joined onto the repo root on Windows.
func TestNullHooksPathDisablesHookInstall(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.hooksPath=/dev/null'")

	var out bytes.Buffer
	ensureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "git hooks disabled by core.hooksPath=/dev/null") {
		t.Fatalf("disabled hooks not narrated: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(st.Root, "dev")); !os.IsNotExist(err) {
		t.Fatalf("null hooks path created repo-local dev directory: %v", err)
	}
	for _, h := range specHookScripts {
		if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", h.name)); !os.IsNotExist(err) {
			t.Fatalf("%s installed despite disabled hooks: %v", h.name, err)
		}
	}
	if got := specHooksSummary(st.Root); !strings.Contains(got, "hooks disabled") {
		t.Fatalf("status does not report disabled hooks: %q", got)
	}
	var check bytes.Buffer
	_ = cmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "WARN  git hooks disabled") {
		t.Fatalf("check does not warn about disabled hooks:\n%s", check.String())
	}
	if strings.Contains(check.String(), "pre-push hook missing") {
		t.Fatalf("disabled hooks reported as ordinary missing hooks:\n%s", check.String())
	}

	// Older binaries may already have written generated output to the wrongly
	// joined path. Surface it, but leave deletion to the user.
	writeFile(t, st, "dev/null/pre-push", prePushHook)
	out.Reset()
	ensureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "accidental spec-generated hook output") {
		t.Fatalf("accidental generated output not narrated by sync: %q", out.String())
	}
	check.Reset()
	_ = cmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "accidental spec-generated hook output") {
		t.Fatalf("accidental generated output not reported by check:\n%s", check.String())
	}
}

func TestPersistentNullHooksPathDisablesHookInstall(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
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
	st := setupRepo(t)
	gitInit(t, st)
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
