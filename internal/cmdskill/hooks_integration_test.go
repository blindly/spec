package cmdskill_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// FEAT-054: a same-named repo hook replaces a built-in wholesale; removing
// the override restores the embedded default on the next sync.
func TestRepoHookOverridesAndRestoresBuiltIn(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	custom := "#!/bin/sh\necho custom pre-push\n"
	testutil.WriteFile(t, st, ".spec/hooks/pre-push", custom)

	cmdskill.TestAccessEnsureSpecHooks(st.Root, io.Discard)
	if got := cmdskill.TestAccessReadRepoHook(t, st, "pre-push"); got != custom {
		t.Fatalf("override not installed:\n%q", got)
	}
	if strings.Contains(cmdskill.TestAccessReadRepoHook(t, st, "pre-push"), "spec hook pre-push") {
		t.Fatal("repo override must replace, not chain, the built-in trampoline")
	}
	var check bytes.Buffer
	_ = cmdcheck.CmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "without invoking 'spec hook pre-push'") {
		t.Fatalf("check should warn that the override drops coverage:\n%s", check.String())
	}

	if err := os.Remove(filepath.Join(st.Root, ".spec", "hooks", "pre-push")); err != nil {
		t.Fatal(err)
	}
	cmdskill.TestAccessEnsureSpecHooks(st.Root, io.Discard)
	if got := cmdskill.TestAccessReadRepoHook(t, st, "pre-push"); got != cmdskill.PrePushHook {
		t.Fatalf("built-in pre-push not restored after override removal:\n%q", got)
	}
}

// FEAT-054: a foreign hook wins the first ownership conflict even when the
// repo later adds a same-named source; spec reports instead of clobbering.
func TestRepoHookDoesNotClobberForeignHook(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	foreign := "#!/bin/sh\necho foreign\n"
	installed := filepath.Join(st.Root, ".git", "hooks", "post-checkout")
	if err := os.WriteFile(installed, []byte(foreign), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, ".spec/hooks/post-checkout", "#!/bin/sh\necho repo\n")

	var out bytes.Buffer
	cmdskill.TestAccessEnsureSpecHooks(st.Root, &out)
	if got := cmdskill.TestAccessReadRepoHook(t, st, "post-checkout"); got != foreign {
		t.Fatalf("foreign hook clobbered:\n%q", got)
	}
	if !strings.Contains(out.String(), "unmanaged post-checkout hook") {
		t.Fatalf("foreign hook not narrated: %q", out.String())
	}
	if got := cmdskill.SpecHooksSummary(st.Root); !strings.Contains(got, "post-checkout: unmanaged (repo)") {
		t.Fatalf("foreign repo hook misreported: %q", got)
	}
	var check bytes.Buffer
	_ = cmdcheck.CmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "WARN  post-checkout hook unmanaged") {
		t.Fatalf("check should report the unmanaged repo hook:\n%s", check.String())
	}
}

// FEAT-054: invalid filenames are ignored with warnings; unknown but
// hook-shaped names install for forward compatibility and check warns.
func TestRepoHookNamesValidated(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, ".spec/hooks/README.md", "# docs\n")
	testutil.WriteFile(t, st, ".spec/hooks/prepush", "#!/bin/sh\nexit 0\n")

	var syncOut bytes.Buffer
	cmdskill.TestAccessEnsureSpecHooks(st.Root, &syncOut)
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
	_ = cmdcheck.CmdCheck(&check, io.Discard)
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
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	payload := "#!/bin/sh\necho source\n"
	testutil.WriteFile(t, st, ".spec/hooks/post-checkout", payload)
	if out, err := exec.Command("git", "-C", st.Root, "config", "core.hooksPath", ".spec/hooks").CombinedOutput(); err != nil {
		t.Fatalf("git config core.hooksPath: %v\n%s", err, out)
	}

	var out bytes.Buffer
	cmdskill.TestAccessEnsureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "does not install generated hooks into the repo source dir") {
		t.Fatalf("source-dir collision not narrated: %q", out.String())
	}
	data, err := os.ReadFile(filepath.Join(st.Root, ".spec", "hooks", "post-checkout"))
	if err != nil || string(data) != payload {
		t.Fatalf("source hook modified: %v\n%q", err, data)
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "hooks", cmdskill.TestAccessSpecHookManifestFile)); !os.IsNotExist(err) {
		t.Fatalf("manifest written into source dir: %v", err)
	}
	if got := cmdskill.SpecHooksSummary(st.Root); !strings.Contains(got, "generated hook installs disabled") {
		t.Fatalf("status does not report source-dir collision: %q", got)
	}
	var check bytes.Buffer
	_ = cmdcheck.CmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "git hooks dir is .spec/hooks") {
		t.Fatalf("check does not report source-dir collision:\n%s", check.String())
	}
}

// A transient core.hooksPath=/dev/null override must disable hook install
// cleanly instead of being joined onto the repo root on Windows.
func TestNullHooksPathDisablesHookInstall(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.hooksPath=/dev/null'")

	var out bytes.Buffer
	cmdskill.TestAccessEnsureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "git hooks disabled by core.hooksPath=/dev/null") {
		t.Fatalf("disabled hooks not narrated: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(st.Root, "dev")); !os.IsNotExist(err) {
		t.Fatalf("null hooks path created repo-local dev directory: %v", err)
	}
	for _, h := range cmdskill.SpecHookScripts {
		if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", h.Name)); !os.IsNotExist(err) {
			t.Fatalf("%s installed despite disabled hooks: %v", h.Name, err)
		}
	}
	if got := cmdskill.SpecHooksSummary(st.Root); !strings.Contains(got, "hooks disabled") {
		t.Fatalf("status does not report disabled hooks: %q", got)
	}
	var check bytes.Buffer
	_ = cmdcheck.CmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "WARN  git hooks disabled") {
		t.Fatalf("check does not warn about disabled hooks:\n%s", check.String())
	}
	if strings.Contains(check.String(), "pre-push hook missing") {
		t.Fatalf("disabled hooks reported as ordinary missing hooks:\n%s", check.String())
	}

	// Older binaries may already have written generated output to the wrongly
	// joined path. Surface it, but leave deletion to the user.
	testutil.WriteFile(t, st, "dev/null/pre-push", cmdskill.PrePushHook)
	out.Reset()
	cmdskill.TestAccessEnsureSpecHooks(st.Root, &out)
	if !strings.Contains(out.String(), "accidental spec-generated hook output") {
		t.Fatalf("accidental generated output not narrated by sync: %q", out.String())
	}
	check.Reset()
	_ = cmdcheck.CmdCheck(&check, io.Discard)
	if !strings.Contains(check.String(), "accidental spec-generated hook output") {
		t.Fatalf("accidental generated output not reported by check:\n%s", check.String())
	}
}
