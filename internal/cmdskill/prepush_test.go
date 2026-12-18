package cmdskill

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
)

// Hook trampolines may be newer than the spec binary on PATH. pre-push
// fails closed, but with an actionable compatibility message rather than
// leaking the binary's internal unknown-command error.
func TestHookTrampolinesHandleSpecWithoutHookCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX hook scripts")
	}
	st := setup(t)
	testutil.GitInit(t, st)
	hooksInfo, ok := ResolveGitHooksDir(st.Root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	hooksDir := hooksInfo.Dir
	testutil.FakeSpecWithoutHookCommand(t)

	prePush := filepath.Join(hooksDir, "pre-push")
	if err := os.WriteFile(prePush, []byte(PrePushHook), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(prePush).CombinedOutput()
	if err == nil {
		t.Fatal("pre-push must fail closed without hook support")
	}
	if !strings.Contains(string(out), "does not support 'spec hook'") ||
		!strings.Contains(string(out), "upgrade spec") ||
		!strings.Contains(string(out), "SPEC_SKIP=1 git push") {
		t.Fatalf("pre-push should give upgrade/bypass guidance:\n%s", out)
	}
	if strings.Contains(string(out), "unknown command") {
		t.Fatalf("internal unknown-command error leaked:\n%s", out)
	}

	commitMsg := filepath.Join(hooksDir, "commit-msg")
	if err := os.WriteFile(commitMsg, []byte(commitMsgHook), 0o755); err != nil {
		t.Fatal(err)
	}
	msg := filepath.Join(st.Root, "msg")
	if err := os.WriteFile(msg, []byte("feat: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command(commitMsg, msg).CombinedOutput()
	if err != nil {
		t.Fatalf("advisory commit-msg must never block: %v\n%s", err, out)
	}
	if len(out) != 0 {
		t.Fatalf("advisory hook should skip quietly under version skew:\n%s", out)
	}
}

// FEAT-036: the managed hooks install executable, refresh when stale,
// and never clobber an unmanaged hook.
func TestPrePushHookInstall(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st) // setupRepo ran before .git existed
	var buf bytes.Buffer
	ensureSpecHooks(st.Root, &buf)
	for _, h := range SpecHookScripts {
		hook := filepath.Join(st.Root, ".git", "hooks", h.Name)
		data, err := os.ReadFile(hook)
		if err != nil {
			t.Fatalf("%s hook not installed: %v", h.Name, err)
		}
		if !strings.Contains(string(data), SpecHookMarker) {
			t.Fatalf("%s hook missing marker", h.Name)
		}
		if !strings.HasPrefix(string(data), "#!/bin/sh\n") || strings.Contains(string(data), "bash") {
			t.Fatalf("%s hook must be POSIX sh without a bash dependency:\n%s", h.Name, data)
		}
		if fi, _ := os.Stat(hook); fi.Mode()&0o111 == 0 && runtime.GOOS != "windows" {
			t.Fatalf("%s hook not executable", h.Name)
		}
		if sh, err := exec.LookPath("sh"); err == nil {
			if out, err := exec.Command(sh, "-n", hook).CombinedOutput(); err != nil {
				t.Fatalf("%s hook has invalid POSIX sh syntax: %v\n%s", h.Name, err, out)
			}
		}
	}
	// unmanaged hook left alone, noted. Removing the manifest simulates a
	// pre-existing foreign hook: once spec has installed a hook, local edits
	// to that generated copy are refreshable output rather than ownership.
	hook := filepath.Join(st.Root, ".git", "hooks", "pre-push")
	_ = os.Remove(filepath.Join(st.Root, ".git", "hooks", specHookManifestFile))
	custom := "#!/bin/sh\n# user's own hook\n"
	os.WriteFile(hook, []byte(custom), 0o755)
	buf.Reset()
	ensureSpecHooks(st.Root, &buf)
	data, _ := os.ReadFile(hook)
	if string(data) != custom || !strings.Contains(buf.String(), "unmanaged") {
		t.Fatalf("unmanaged hook mishandled: %q", buf.String())
	}
	// stale managed hook refreshes
	os.WriteFile(hook, []byte(SpecHookMarker+"\n# old\n"), 0o755)
	ensureSpecHooks(st.Root, io.Discard)
	data, _ = os.ReadFile(hook)
	if string(data) != PrePushHook {
		t.Fatal("stale managed hook not refreshed")
	}
}

// Sync must not recreate the bootstrap deadlock it is meant to repair:
// replacing a working legacy self-contained hook with a trampoline that the
// PATH binary cannot execute would break raw git pushes. Already-broken
// delegating trampolines still refresh so they gain the clearer failure.
func TestSyncPreservesLegacyHookWhenPathSpecLacksHookCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX hook scripts")
	}
	st := setup(t)
	testutil.GitInit(t, st)
	hooksInfo, ok := ResolveGitHooksDir(st.Root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	hooksDir := hooksInfo.Dir
	testutil.FakeSpecWithoutHookCommand(t)

	legacy := SpecHookMarker + "\n# legacy self-contained hook\n"
	prePush := filepath.Join(hooksDir, "pre-push")
	if err := os.WriteFile(prePush, []byte(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	ensureSpecHooks(st.Root, &out)
	if data, _ := os.ReadFile(prePush); string(data) != legacy {
		t.Fatal("sync replaced a legacy hook despite incompatible PATH spec")
	}
	if !strings.Contains(out.String(), "predates 'spec hook'") {
		t.Fatalf("sync should explain the deferred refresh:\n%s", out.String())
	}

	delegating := SpecHookMarker + "\nspec hook pre-push\n"
	if err := os.WriteFile(prePush, []byte(delegating), 0o755); err != nil {
		t.Fatal(err)
	}
	ensureSpecHooks(st.Root, io.Discard)
	if data, _ := os.ReadFile(prePush); string(data) != PrePushHook {
		t.Fatal("sync should refresh an already-delegating trampoline with compatibility guidance")
	}
}

// FEAT-036: commit-msg blocks unattested code commits without a spec update.
func TestCommitMsgHookCoverage(t *testing.T) {
	st := setup(t)
	testutil.GitInit(t, st)
	ensureSpecHooks(st.Root, io.Discard)
	msg := filepath.Join(st.Root, ".git", "COMMIT_EDITMSG")

	run := func(message string) string {
		t.Helper()
		if err := os.WriteFile(msg, []byte(message), 0o644); err != nil {
			t.Fatal(err)
		}
		err := CmdHook(strings.NewReader(""), io.Discard, io.Discard, []string{"commit-msg", msg})
		if err != nil {
			return err.Error()
		}
		return ""
	}

	os.WriteFile(filepath.Join(st.Root, "foo.go"), []byte("package x\n"), 0o644)
	exec.Command("git", "-C", st.Root, "add", "foo.go").Run()
	if out := run("wip\n"); !strings.Contains(out, "Spec-Exempt") {
		t.Fatalf("spec-less code commit should be blocked:\n%s", out)
	}
	if out := run("fix\n\nSpec-Exempt: restores documented behavior\n"); out != "" {
		t.Fatalf("exempt commit should stay quiet:\n%s", out)
	}
	if out := run("fix: panic on empty config\n"); out != "" {
		t.Fatalf("non-feat: prefix should stay quiet:\n%s", out)
	}
	if out := run("feat: undocumented knob\n"); !strings.Contains(out, "Spec-Exempt") {
		t.Fatalf("feat: without a spec should be blocked:\n%s", out)
	}
	os.WriteFile(filepath.Join(st.Root, "specs", "features", "FEAT-001-x.md"),
		[]byte("---\nid: FEAT-001\ntype: feature\nstatus: draft\n---\n# x\n"), 0o644)
	exec.Command("git", "-C", st.Root, "add", "specs/").Run()
	if out := run("add feature\n"); out != "" {
		t.Fatalf("spec-covered commit should stay quiet:\n%s", out)
	}
}

// FEAT-036: the hook blocks pushes that touch files outside specs/
// without a spec change; SPEC_SKIP=1 bypasses.
func TestPrePushHookEnforcement(t *testing.T) {
	st := setup(t)
	commit := testutil.GitInit(t, st)
	var buf bytes.Buffer
	ensureSpecHooks(st.Root, &buf)
	rev := func(ref string) string {
		b, err := exec.Command("git", "-C", st.Root, "rev-parse", ref).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	push := func(local, remote string, env ...string) (int, string) {
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			old, had := os.LookupEnv(k)
			os.Setenv(k, v)
			defer func() {
				if had {
					os.Setenv(k, old)
				} else {
					os.Unsetenv(k)
				}
			}()
		}
		var errs bytes.Buffer
		stdin := fmt.Sprintf("refs/heads/m %s refs/heads/m %s\n", local, remote)
		if err := CmdHook(strings.NewReader(stdin), io.Discard, &errs, []string{"pre-push"}); err != nil {
			return 1, errs.String()
		}
		return 0, errs.String()
	}

	commit("baseline")
	base := rev("HEAD")
	// newline-delimited git output must not split paths containing spaces;
	// .spec paths are spec infrastructure, not behavior changes.
	testutil.WriteFile(t, st, ".spec/config with space.yml", "x: y\n")
	commit("config")
	if code, errOut := push(rev("HEAD"), base); code != 0 {
		t.Fatalf(".spec-only push with a spaced filename should pass:\n%s", errOut)
	}
	base = rev("HEAD")
	os.WriteFile(filepath.Join(st.Root, "foo.go"), []byte("package x\n"), 0o644)
	commit("code only")
	codeOnly := rev("HEAD")
	os.WriteFile(filepath.Join(st.Root, "specs", "features", "FEAT-001-x.md"),
		[]byte("---\nid: FEAT-001\ntype: feature\nstatus: draft\n---\n# x\n"), 0o644)
	commit("spec")

	if code, errOut := push(codeOnly, base); code == 0 {
		t.Fatalf("code-only push should fail: %s", errOut)
	} else if !strings.Contains(errOut, "SPEC_SKIP") {
		t.Fatalf("failure should mention the escape hatch:\n%s", errOut)
	}
	if code, _ := push(rev("HEAD"), base); code != 0 {
		t.Fatal("push including a spec change should pass")
	}
	if code, _ := push(codeOnly, base, "SPEC_SKIP=1"); code != 0 {
		t.Fatal("SPEC_SKIP=1 should bypass")
	}

	// a Spec-Exempt trailer attests a defect fix
	os.WriteFile(filepath.Join(st.Root, "fix.go"), []byte("package x\n"), 0o644)
	commit("defect fix\n\nSpec-Exempt: restores documented behavior")
	marked := rev("HEAD")
	if code, _ := push(marked, rev("HEAD~1")); code != 0 {
		t.Fatal("Spec-Exempt commit should pass")
	}
	// so does a non-feat conventional-commit prefix
	os.WriteFile(filepath.Join(st.Root, "fix2.go"), []byte("package x\n"), 0o644)
	commit("fix: panic on empty config")
	if code, _ := push(rev("HEAD"), marked); code != 0 {
		t.Fatal("fix: prefix should pass")
	}
	// feat: declares behavior work — it is never an attestation
	os.WriteFile(filepath.Join(st.Root, "feat.go"), []byte("package x\n"), 0o644)
	commit("feat: undocumented knob")
	feat := rev("HEAD")
	if code, errOut := push(feat, rev("HEAD~1")); code == 0 {
		t.Fatal("feat: commit without a spec should fail")
	} else if !strings.Contains(errOut, "Spec-Exempt") {
		t.Fatalf("failure should name the remedy:\n%s", errOut)
	}
	// a plain unmarked commit fails too, named in the output
	os.WriteFile(filepath.Join(st.Root, "more.go"), []byte("package x\n"), 0o644)
	commit("drive-by")
	code, errOut := push(rev("HEAD"), feat)
	if code == 0 || !strings.Contains(errOut, "drive-by") {
		t.Fatalf("unmarked commit should fail naming it: %d\n%s", code, errOut)
	}
}
