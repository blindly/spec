package cmdgit

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func installIncompatibleSpecHook(t *testing.T, st spec.Store) {
	t.Helper()
	hooksInfo, ok := cmdskill.ResolveGitHooksDir(st.Root)
	if !ok {
		t.Fatal("no git hooks dir")
	}
	hooksDir := hooksInfo.Dir
	hook := filepath.Join(hooksDir, "pre-push")
	if err := os.WriteFile(hook, []byte(cmdskill.PrePushHook), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.FakeSpecWithoutHookCommand(t)
}

func addTestOrigin(t *testing.T, st spec.Store) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	run("init", "--bare", remote)
	run("remote", "add", "origin", remote)
}

// A first-party push enforces coverage itself, then skips only the
// spec-managed hook duplicate. The hook may be newer than the spec binary
// on PATH during a release bootstrap and must not deadlock the push.
func TestSpecPushSkipsIncompatibleManagedHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX hook scripts")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "a.txt", "x")
	commit("chore: baseline")
	addTestOrigin(t, st)
	installIncompatibleSpecHook(t, st)

	var out, errs bytes.Buffer
	if err := CmdPush(&out, &errs, nil); err != nil {
		t.Fatalf("first-party push must not depend on the hook trampoline binary: %v\n%s", err, errs.String())
	}
}

// The push is an operation users need to trust: stream git's own output
// (which reports the remote and source -> target mapping) and make the
// confirmation name the same route.
func TestSpecPushShowsOutputAndRoute(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "a.txt", "x")
	commit("chore: baseline")
	addTestOrigin(t, st)
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))

	var out, errs bytes.Buffer
	if err := CmdPush(&out, &errs, nil); err != nil {
		t.Fatalf("push: %v\n%s", err, errs.String())
	}
	mapping := branch + " -> " + branch
	if !strings.Contains(errs.String(), "To ") || !strings.Contains(errs.String(), mapping) {
		t.Fatalf("git push output should stream through; want remote and %q:\n%s", mapping, errs.String())
	}
	if !strings.Contains(out.String(), "pushed "+mapping+" (origin)") {
		t.Fatalf("confirmation should name source, target, and remote:\n%s", out.String())
	}
}

// A local remote-tracking ref is only a cache. If the real remote was
// rewound after the last fetch, spec push must still publish HEAD rather
// than trusting the stale cache and reporting a false no-op.
func TestSpecPushDoesNotTrustStaleTrackingRef(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "a.txt", "one")
	commit("chore: one")
	first := strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD"))
	testutil.WriteFile(t, st, "b.txt", "two")
	commit("chore: two")
	addTestOrigin(t, st)
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))

	if err := CmdPush(io.Discard, io.Discard, nil); err != nil {
		t.Fatalf("initial push: %v", err)
	}
	// Rewind the real remote without fetching. The tracking ref still has
	// the second commit, which used to produce a false already-up-to-date.
	remoteURL := strings.TrimSpace(git.Must(st.Root, "remote", "get-url", "origin"))
	cmd := exec.Command("git", "--git-dir", remoteURL, "update-ref", "refs/heads/"+branch, first)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rewind remote: %v\n%s", err, out)
	}

	var out bytes.Buffer
	if err := CmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("push after remote rewind: %v", err)
	}
	if strings.Contains(out.String(), "already up to date") {
		t.Fatalf("stale tracking ref caused a false no-op:\n%s", out.String())
	}
	head := strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD"))
	remoteHead := strings.Fields(git.Must(st.Root, "ls-remote", "origin", "refs/heads/"+branch))[0]
	if remoteHead != head {
		t.Fatalf("remote was not republished: remote %s local %s", remoteHead, head)
	}
}

func TestPushFailureDoesNotEchoArgv(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "a.txt", "x")
	commit("chore: baseline")
	testutil.WriteFile(t, st, ".spec/config.yml", "push_command: ./missing-push secret-token\n")

	err := CmdPush(io.Discard, io.Discard, nil)
	if err == nil {
		t.Fatal("missing push command should fail")
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("push error copied secret argv: %v", err)
	}
}

// FEAT-042: spec push runs the coverage gate in-process before pushing.
func TestSpecPush(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "a.txt", "x")
	commit("chore: baseline")

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	run("init", "--bare", remote)
	run("remote", "add", "origin", remote)

	var out, errs bytes.Buffer

	// uncovered + unattested commit → refused, names the commit
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	commit("code only")
	if err := CmdPush(&out, &errs, nil); err == nil {
		t.Fatal("unattested uncovered push must refuse")
	}
	if !strings.Contains(errs.String(), "Spec-Exempt") {
		t.Fatalf("want the attestation guidance:\n%s", errs.String())
	}

	// --force is an explicit one-shot bypass in addition to forcing the push.
	out.Reset()
	errs.Reset()
	if err := CmdPush(&out, &errs, []string{"--force"}); err != nil {
		t.Fatalf("--force should bypass the gate and push: %v\n%s", err, errs.String())
	}
	if !strings.Contains(errs.String(), "--force") ||
		!strings.Contains(errs.String(), "coverage check bypassed") {
		t.Fatalf("force bypass should be visible:\n%s", errs.String())
	}

	// The force bypass is one-shot: the next uncovered unattested push refuses.
	testutil.WriteFile(t, st, "foo2.go", "package x\n")
	commit("code only again")
	if err := CmdPush(&out, &errs, nil); err == nil {
		t.Fatal("force bypass must not stick to later pushes")
	}

	// SPEC_SKIP bypasses — same contract as the hook
	t.Setenv("SPEC_SKIP", "1")
	out.Reset()
	if err := CmdPush(&out, &errs, nil); err != nil {
		t.Fatalf("SPEC_SKIP should push: %v\n%s", err, errs.String())
	}
	t.Setenv("SPEC_SKIP", "")

	// covered range: a specs/ change pushes without attestation
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	testutil.WriteFile(t, st, "bar.go", "package x\n")
	commit("feat: new thing")
	out.Reset()
	if err := CmdPush(&out, &errs, nil); err != nil {
		t.Fatalf("spec-covered push should pass: %v\n%s", err, errs.String())
	}
	if !strings.Contains(out.String(), "pushed") {
		t.Fatalf("want pushed confirmation:\n%s", out.String())
	}

	// second push with nothing new → honest no-op, not "pushed"
	out.Reset()
	if err := CmdPush(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "already up to date") {
		t.Fatalf("no-op push must say so:\n%s", out.String())
	}

	// amended (rewritten) commit → plain push rejected, --force lands it
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# z\n")
	run("add", "specs/features/FEAT-009-x.md")
	run("commit", "--amend", "--no-edit", "-m", "feat: new thing")
	if err := CmdPush(&out, io.Discard, nil); err == nil {
		t.Fatal("rewritten history without --force must fail")
	}
	out.Reset()
	if err := CmdPush(&out, io.Discard, []string{"--force"}); err != nil {
		t.Fatalf("--force should land rewritten history: %v", err)
	}
	if !strings.Contains(out.String(), "pushed") {
		t.Fatalf("want pushed confirmation:\n%s", out.String())
	}

	// non-feat: prefix attests — pushes even when uncovered
	testutil.WriteFile(t, st, "baz.go", "package x\n")
	commit("fix: regression")
	if err := CmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("non-feat: prefix attests: %v", err)
	}

	// push_command redirects the push — {ref} expands to the branch
	backup := filepath.Join(t.TempDir(), "b.git")
	run("init", "--bare", backup)
	run("remote", "add", "backup", backup)
	testutil.WriteFile(t, st, ".spec/config.yml", "push_command: git push backup {ref}\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# y\n")
	commit("chore: another")
	if err := CmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("push_command should redirect: %v", err)
	}
	got := strings.TrimSpace(git.Must(st.Root, "ls-remote", "backup", "HEAD"))
	if got == "" {
		t.Fatal("push_command target did not receive the branch")
	}

	// Even a parseable custom push still runs when its tracking ref is
	// current; the output stays honest about the ref being unchanged.
	out.Reset()
	if err := CmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("repeat push_command should run: %v", err)
	}
	if !strings.Contains(out.String(), "already up to date") ||
		!strings.Contains(out.String(), "ran push_command") {
		t.Fatalf("repeat custom push should report running despite no ref change:\n%s", out.String())
	}
}

// --force is meaningful even when HEAD is an ancestor of the remote: that
// shape also means the remote is ahead and the user wants to rewind it.
// The up-to-date fast path must not swallow an explicit force.
func TestSpecPushForceRewindsRemoteAhead(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("chore: baseline")
	run := func(dir string, args ...string) {
		t.Helper()
		argv := append([]string{"-C", dir}, args...)
		cmd := exec.Command("git", argv...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	run(st.Root, "init", "--bare", remote)
	run(st.Root, "remote", "add", "origin", remote)
	t.Setenv("SPEC_SKIP", "1")
	if err := CmdPush(io.Discard, io.Discard, nil); err != nil {
		t.Fatalf("initial push: %v", err)
	}
	t.Setenv("SPEC_SKIP", "")
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))

	// Another clone moves the remote ahead; fetching makes HEAD an ancestor
	// of origin/<branch>, which is a plain-push no-op but a valid force target.
	other := filepath.Join(t.TempDir(), "clone")
	cmd := exec.Command("git", "clone", remote, other)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	run(other, "config", "user.name", "t")
	run(other, "config", "user.email", "t@t")
	if err := os.WriteFile(filepath.Join(other, "remote-only.txt"), []byte("remote\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(other, "add", "remote-only.txt")
	run(other, "commit", "-m", "chore: remote ahead")
	run(other, "push", "origin", branch)
	run(st.Root, "fetch", "origin")
	if _, err := git.Out(st.Root, "merge-base", "--is-ancestor", "HEAD", "origin/"+branch); err != nil {
		t.Fatal("test setup: HEAD should be an ancestor of the remote")
	}

	var out bytes.Buffer
	if err := CmdPush(&out, io.Discard, []string{"--force"}); err != nil {
		t.Fatalf("force push should rewind the remote: %v", err)
	}
	if strings.Contains(out.String(), "already up to date") {
		t.Fatalf("force push must not take the no-op path:\n%s", out.String())
	}
	local := strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD"))
	remoteHead := strings.Fields(git.Must(st.Root, "ls-remote", "origin", "refs/heads/"+branch))[0]
	if remoteHead != local {
		t.Fatalf("remote was not rewound: remote %s local %s", remoteHead, local)
	}
}

// A custom push_command may exist for side effects beyond git's standard
// push. Even when the origin tracking ref is current, spec push must run it.
func TestSpecPushCustomCommandRunsWhenOriginCurrent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake push command")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("chore: baseline")
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// No real origin is needed: the stale fast path only consults the
	// remote-tracking ref.
	run("update-ref", "refs/remotes/origin/"+branch, "HEAD")

	called := filepath.Join(st.Root, "push-command-called")
	script := filepath.Join(st.Root, "capture-push.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+called+"\necho custom-push-visible\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, ".spec/config.yml", "push_command: "+script+" {ref}\n")

	var out bytes.Buffer
	if err := CmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("custom push command: %v", err)
	}
	if !strings.Contains(out.String(), "custom-push-visible") {
		t.Fatalf("custom command output should stream through:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "pushed "+branch+" via push_command") {
		t.Fatalf("opaque custom command should be identified in confirmation:\n%s", out.String())
	}
	data, err := os.ReadFile(called)
	if err != nil {
		t.Fatalf("custom push command did not run: %v", err)
	}
	if strings.TrimSpace(string(data)) != branch {
		t.Fatalf("push command args = %q, want branch %q", data, branch)
	}
}

// spec release uses the same first-party push machinery for both the
// branch and tag; both outputs must stay visible.
func TestSpecReleaseShowsPushOutputAndRoute(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "VERSION", "9.25.01-build-010000\n")
	commit("chore: baseline")
	addTestOrigin(t, st)
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"\nrelease: true\n")
	commit("chore: enable release")

	var out, errs bytes.Buffer
	if err := CmdRelease(&out, &errs, nil); err != nil {
		t.Fatalf("release: %v\n%s", err, errs.String())
	}
	data, _ := os.ReadFile(filepath.Join(st.Root, "VERSION"))
	stamp := strings.TrimSpace(string(data))
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))
	if !strings.Contains(out.String(), "pushed "+branch+" -> "+branch+" (origin)") ||
		!strings.Contains(out.String(), "pushed v"+stamp+" -> v"+stamp+" (origin)") {
		t.Fatalf("release should confirm branch and tag routes:\n%s", out.String())
	}
	if strings.Count(errs.String(), "To ") < 2 {
		t.Fatalf("release should stream branch and tag push output:\n%s", errs.String())
	}
}

func TestPushRoute(t *testing.T) {
	argv, err := pushArgv("", "master", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := pushRoute(argv, "master", ""); got != "master -> master (origin)" {
		t.Fatalf("default route = %q", got)
	}

	argv, err = pushArgv("git push backup {ref}:main", "master", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := pushRoute(argv, "master", "git push backup {ref}:main"); got != "master -> main (backup)" {
		t.Fatalf("refspec route = %q", got)
	}

	argv, err = pushArgv("git push -u backup {ref}", "master", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := pushRoute(argv, "master", "git push -u backup {ref}"); got != "master -> master (backup)" {
		t.Fatalf("optioned git route = %q", got)
	}

	argv, err = pushArgv("git push backup refs/heads/master:refs/heads/main", "master", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := pushRoute(argv, "master", "git push backup refs/heads/master:refs/heads/main"); got != "master -> main (backup)" {
		t.Fatalf("full refspec route = %q", got)
	}

	argv, err = pushArgv("./deploy.sh {ref}", "master", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := pushRoute(argv, "master", "./deploy.sh {ref}"); got != "master via push_command" {
		t.Fatalf("opaque route = %q", got)
	}
}

// push_on_commit: true makes a successful spec commit run the same gated
// push — a refused push fails the command but keeps the commit.
func TestCommitPushOnCommit(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	remote := filepath.Join(t.TempDir(), "r.git")
	run("init", "--bare", remote)
	run("remote", "add", "origin", remote)

	testutil.WriteFile(t, st, ".spec/config.yml", "push_on_commit: true\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")

	var out, errs bytes.Buffer
	if err := CmdCommit(&out, &errs, []string{"-m", "chore: add spec"}); err != nil {
		t.Fatalf("commit with push_on_commit: %v\n%s", err, errs.String())
	}
	if got := strings.TrimSpace(git.Must(st.Root, "ls-remote", "origin", "HEAD")); got == "" {
		t.Fatalf("push_on_commit did not push:\n%s\n%s", out.String(), errs.String())
	}
}

func TestPushArgvForce(t *testing.T) {
	// default command gets the lease injected
	argv, err := pushArgv("", "master", true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(argv, " ") != "git push --force-with-lease origin master" {
		t.Fatalf("got %v", argv)
	}
	// parseable git push gets it injected after `push`
	argv, err = pushArgv("git push backup {ref}", "master", true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(argv, " ") != "git push --force-with-lease backup master" {
		t.Fatalf("got %v", argv)
	}
	// {force} placeholder: present when forcing, gone when not
	argv, err = pushArgv("git push {force} backup {ref}", "master", true)
	if err != nil || strings.Join(argv, " ") != "git push --force-with-lease backup master" {
		t.Fatalf("got %v %v", argv, err)
	}
	argv, err = pushArgv("git push {force} backup {ref}", "master", false)
	if err != nil || strings.Join(argv, " ") != "git push backup master" {
		t.Fatalf("got %v %v", argv, err)
	}
	// non-git custom command → clear error
	if _, err := pushArgv("./deploy.sh {ref}", "master", true); err == nil ||
		!strings.Contains(err.Error(), "{force}") {
		t.Fatalf("custom command should demand {force}: %v", err)
	}
}

func TestRedirectedPushChecksDestinationCoverage(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	addTestOrigin(t, st)
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))
	push := func(refspec string) {
		t.Helper()
		if out, err := git.Out(st.Root, "push", "origin", refspec); err != nil {
			t.Fatalf("git push %s: %v\n%s", refspec, err, out)
		}
	}

	commit("chore: baseline")
	push(branch)
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md", "# Existing spec\n")
	commit("docs: spec already on destination")
	const destination = "refs/heads/feature/update"
	push(branch + ":" + destination)
	previous := git.Must(st.Root, "ls-remote", "origin", destination)

	testutil.WriteFile(t, st, ".spec/config.yml", "push_on_commit: true\npush_command: git push origin {ref}:"+destination+"\n")
	testutil.WriteFile(t, st, "code.txt", "incoming code\n")
	var errs bytes.Buffer
	// Simulate an existing commit created with the commit-time check skipped.
	commit("feat: incoming code")
	err := CmdPush(io.Discard, &errs, nil)
	if err == nil || !strings.Contains(err.Error(), "push blocked") {
		t.Fatalf("expected coverage refusal, got %v\n%s", err, &errs)
	}
	if got := git.Must(st.Root, "ls-remote", "origin", destination); got != previous {
		t.Fatalf("refused push changed destination: %s", got)
	}

	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md", "# Updated spec\n")
	errs.Reset()
	if err := CmdCommit(io.Discard, &errs, []string{"-m", "docs: cover incoming code"}); err != nil {
		t.Fatalf("covered push: %v\n%s", err, &errs)
	}
	remote := strings.Fields(git.Must(st.Root, "ls-remote", "origin", destination))
	if len(remote) == 0 || remote[0] != strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD")) {
		t.Fatalf("destination did not receive the covered update: %v", remote)
	}
}
