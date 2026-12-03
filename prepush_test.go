package main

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
)

func fakeSpecWithoutHookCommand(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	fake := "#!/bin/sh\necho 'spec: unknown command \"hook\"' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "spec"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Hook trampolines may be newer than the spec binary on PATH. pre-push
// fails closed, but with an actionable compatibility message rather than
// leaking the binary's internal unknown-command error.
func TestHookTrampolinesHandleSpecWithoutHookCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX hook scripts")
	}
	st := setupRepo(t)
	gitInit(t, st)
	hooksInfo, ok := resolveGitHooksDir(st.Root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	hooksDir := hooksInfo.Dir
	fakeSpecWithoutHookCommand(t)

	prePush := filepath.Join(hooksDir, "pre-push")
	if err := os.WriteFile(prePush, []byte(prePushHook), 0o755); err != nil {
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
	st := setupRepo(t)
	gitInit(t, st) // setupRepo ran before .git existed
	var buf bytes.Buffer
	ensureSpecHooks(st.Root, &buf)
	for _, h := range specHookScripts {
		hook := filepath.Join(st.Root, ".git", "hooks", h.name)
		data, err := os.ReadFile(hook)
		if err != nil {
			t.Fatalf("%s hook not installed: %v", h.name, err)
		}
		if !strings.Contains(string(data), specHookMarker) {
			t.Fatalf("%s hook missing marker", h.name)
		}
		if !strings.HasPrefix(string(data), "#!/bin/sh\n") || strings.Contains(string(data), "bash") {
			t.Fatalf("%s hook must be POSIX sh without a bash dependency:\n%s", h.name, data)
		}
		if fi, _ := os.Stat(hook); fi.Mode()&0o111 == 0 && runtime.GOOS != "windows" {
			t.Fatalf("%s hook not executable", h.name)
		}
		if sh, err := exec.LookPath("sh"); err == nil {
			if out, err := exec.Command(sh, "-n", hook).CombinedOutput(); err != nil {
				t.Fatalf("%s hook has invalid POSIX sh syntax: %v\n%s", h.name, err, out)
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
	os.WriteFile(hook, []byte(specHookMarker+"\n# old\n"), 0o755)
	ensureSpecHooks(st.Root, io.Discard)
	data, _ = os.ReadFile(hook)
	if string(data) != prePushHook {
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
	st := setupRepo(t)
	gitInit(t, st)
	hooksInfo, ok := resolveGitHooksDir(st.Root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	hooksDir := hooksInfo.Dir
	fakeSpecWithoutHookCommand(t)

	legacy := specHookMarker + "\n# legacy self-contained hook\n"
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

	delegating := specHookMarker + "\nspec hook pre-push\n"
	if err := os.WriteFile(prePush, []byte(delegating), 0o755); err != nil {
		t.Fatal(err)
	}
	ensureSpecHooks(st.Root, io.Discard)
	if data, _ := os.ReadFile(prePush); string(data) != prePushHook {
		t.Fatal("sync should refresh an already-delegating trampoline with compatibility guidance")
	}
}

// FEAT-053: spec sync is the canonical generated-integration sync and
// refreshes hooks; spec skill sync remains the compatibility spelling.
func TestSpecSyncCommand(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st) // setupRepo ran before .git existed, so hooks start absent

	var out, errs bytes.Buffer
	if code := run([]string{"sync", "--force", "--quiet"}, &out, &errs); code != 0 {
		t.Fatalf("spec sync failed: %d\n%s", code, errs.String())
	}
	for _, h := range specHookScripts {
		if data, err := os.ReadFile(filepath.Join(st.Root, ".git", "hooks", h.name)); err != nil ||
			!strings.Contains(string(data), specHookMarker) {
			t.Fatalf("%s hook not installed by spec sync: %v", h.name, err)
		}
	}

	// Compatibility: the old scoped spelling still repairs hooks.
	prePush := filepath.Join(st.Root, ".git", "hooks", "pre-push")
	if err := os.Remove(prePush); err != nil {
		t.Fatal(err)
	}
	if err := cmdSkill(io.Discard, io.Discard, []string{"sync", "--quiet"}); err != nil {
		t.Fatalf("spec skill sync compatibility path: %v", err)
	}
	if _, err := os.Stat(prePush); err != nil {
		t.Fatalf("pre-push not repaired by compatibility spelling: %v", err)
	}

	if err := cmdSync(io.Discard, io.Discard, []string{"--global", "--quiet"}); err != nil {
		t.Fatalf("spec sync --global: %v", err)
	}
	if err := cmdSync(io.Discard, io.Discard, []string{"bogus"}); err == nil {
		t.Fatal("unknown sync argument must fail")
	}
}

// FEAT-036: status reports hook state; check warns when unenforced.
func TestPrePushHookReporting(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	hooksDir := mustGitHooksDir(t, st.Root)

	var out bytes.Buffer
	cmdStatus(&out, io.Discard)
	for _, want := range []string{"pre-push: missing", "commit-msg: missing"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("status should report %q:\n%s", want, out.String())
		}
	}
	var check bytes.Buffer
	cmdCheck(&check, io.Discard)
	for _, want := range []string{"WARN  pre-push hook missing", "WARN  commit-msg hook missing"} {
		if !strings.Contains(check.String(), want) {
			t.Fatalf("check should warn %q:\n%s", want, check.String())
		}
	}

	ensureSpecHooks(st.Root, io.Discard)
	out.Reset()
	cmdStatus(&out, io.Discard)
	if !strings.Contains(out.String(), "pre-push: installed") ||
		!strings.Contains(out.String(), "commit-msg: installed") {
		t.Fatalf("status should report both hooks installed:\n%s", out.String())
	}
	check.Reset()
	if err := cmdCheck(&check, io.Discard); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(check.String(), "hook") {
		t.Fatalf("installed hooks should not warn:\n%s", check.String())
	}

	hook := filepath.Join(hooksDir, "pre-push")
	os.WriteFile(hook, []byte(specHookMarker+"\n# old\n"), 0o755)
	if got := specHooksSummary(st.Root); !strings.Contains(got, "pre-push: outdated") {
		t.Fatalf("stale hook reports %q", got)
	}
	_ = os.Remove(filepath.Join(hooksDir, specHookManifestFile))
	os.WriteFile(hook, []byte("#!/bin/sh\n# mine\n"), 0o755)
	if got := specHooksSummary(st.Root); !strings.Contains(got, "pre-push: unmanaged") {
		t.Fatalf("unmanaged hook reports %q", got)
	}
}

// The installed trampolines depend on the hidden hook command remaining
// wired through the CLI dispatcher.
func TestHookCommandDispatches(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	writeFile(t, st, "foo.go", "package x\n")
	if out, err := exec.Command("git", "-C", st.Root, "add", "foo.go").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	msg := filepath.Join(st.Root, "message")
	if err := os.WriteFile(msg, []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := run([]string{"hook", "commit-msg", msg}, &out, &errs); code != 0 {
		t.Fatalf("hook dispatch failed: %d\n%s", code, errs.String())
	}
	if !strings.Contains(errs.String(), "Spec-Exempt") {
		t.Fatalf("dispatched commit-msg hook should warn:\n%s", errs.String())
	}
}

// FEAT-036: commit-msg warns (never blocks) on spec-less code commits;
// silent for covered or exempt commits.
func TestCommitMsgHookWarning(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
	ensureSpecHooks(st.Root, io.Discard)
	msg := filepath.Join(st.Root, ".git", "COMMIT_EDITMSG")

	run := func(message string) string {
		os.WriteFile(msg, []byte(message), 0o644)
		var errs bytes.Buffer
		if err := cmdHook(strings.NewReader(""), io.Discard, &errs, []string{"commit-msg", msg}); err != nil {
			t.Fatalf("advisory hook must always exit 0: %v", err)
		}
		return errs.String()
	}

	os.WriteFile(filepath.Join(st.Root, "foo.go"), []byte("package x\n"), 0o644)
	exec.Command("git", "-C", st.Root, "add", "foo.go").Run()
	if out := run("wip\n"); !strings.Contains(out, "Spec-Exempt") {
		t.Fatalf("spec-less code commit should warn:\n%s", out)
	}
	if out := run("fix\n\nSpec-Exempt: restores documented behavior\n"); out != "" {
		t.Fatalf("exempt commit should stay quiet:\n%s", out)
	}
	if out := run("fix: panic on empty config\n"); out != "" {
		t.Fatalf("non-feat: prefix should stay quiet:\n%s", out)
	}
	if out := run("feat: undocumented knob\n"); !strings.Contains(out, "Spec-Exempt") {
		t.Fatalf("feat: without a spec should warn:\n%s", out)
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
	st := setupRepo(t)
	commit := gitInit(t, st)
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
		if err := cmdHook(strings.NewReader(stdin), io.Discard, &errs, []string{"pre-push"}); err != nil {
			return 1, errs.String()
		}
		return 0, errs.String()
	}

	commit("baseline")
	base := rev("HEAD")
	// newline-delimited git output must not split paths containing spaces;
	// .spec paths are spec infrastructure, not behavior changes.
	writeFile(t, st, ".spec/config with space.yml", "x: y\n")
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
