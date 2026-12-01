package main

import (
	"bytes"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// FEAT-042: spec push runs the coverage gate in-process before pushing.
func TestSpecPush(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	writeFile(t, st, "a.txt", "x")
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
	writeFile(t, st, "foo.go", "package x\n")
	commit("code only")
	if err := cmdPush(&out, &errs, nil); err == nil {
		t.Fatal("unattested uncovered push must refuse")
	}
	if !strings.Contains(errs.String(), "Spec-Exempt") {
		t.Fatalf("want the attestation guidance:\n%s", errs.String())
	}

	// SPEC_SKIP bypasses — same contract as the hook
	t.Setenv("SPEC_SKIP", "1")
	out.Reset()
	if err := cmdPush(&out, &errs, nil); err != nil {
		t.Fatalf("SPEC_SKIP should push: %v\n%s", err, errs.String())
	}
	t.Setenv("SPEC_SKIP", "")

	// covered range: a specs/ change pushes without attestation
	writeFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	writeFile(t, st, "bar.go", "package x\n")
	commit("feat: new thing")
	out.Reset()
	if err := cmdPush(&out, &errs, nil); err != nil {
		t.Fatalf("spec-covered push should pass: %v\n%s", err, errs.String())
	}
	if !strings.Contains(out.String(), "pushed") {
		t.Fatalf("want pushed confirmation:\n%s", out.String())
	}

	// second push with nothing new → honest no-op, not "pushed"
	out.Reset()
	if err := cmdPush(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "already up to date") {
		t.Fatalf("no-op push must say so:\n%s", out.String())
	}

	// amended (rewritten) commit → plain push rejected, --force lands it
	writeFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# z\n")
	run("add", "specs/features/FEAT-009-x.md")
	run("commit", "--amend", "--no-edit", "-m", "feat: new thing")
	if err := cmdPush(&out, io.Discard, nil); err == nil {
		t.Fatal("rewritten history without --force must fail")
	}
	out.Reset()
	if err := cmdPush(&out, io.Discard, []string{"--force"}); err != nil {
		t.Fatalf("--force should land rewritten history: %v", err)
	}
	if !strings.Contains(out.String(), "pushed") {
		t.Fatalf("want pushed confirmation:\n%s", out.String())
	}

	// non-feat: prefix attests — pushes even when uncovered
	writeFile(t, st, "baz.go", "package x\n")
	commit("fix: regression")
	if err := cmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("non-feat: prefix attests: %v", err)
	}

	// push_command redirects the push — {ref} expands to the branch
	backup := filepath.Join(t.TempDir(), "b.git")
	run("init", "--bare", backup)
	run("remote", "add", "backup", backup)
	writeFile(t, st, ".spec/config.yml", "push_command: git push backup {ref}\n")
	writeFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# y\n")
	commit("chore: another")
	if err := cmdPush(&out, io.Discard, nil); err != nil {
		t.Fatalf("push_command should redirect: %v", err)
	}
	got := strings.TrimSpace(mustGit(st.Root, "ls-remote", "backup", "HEAD"))
	if got == "" {
		t.Fatal("push_command target did not receive the branch")
	}
}

// push_on_commit: true makes a successful spec commit run the same gated
// push — a refused push fails the command but keeps the commit.
func TestCommitPushOnCommit(t *testing.T) {
	st := setupRepo(t)
	gitInit(t, st)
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

	writeFile(t, st, ".spec/config.yml", "push_on_commit: true\n")
	writeFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")

	var out, errs bytes.Buffer
	if err := cmdCommit(&out, &errs, []string{"-m", "chore: add spec"}); err != nil {
		t.Fatalf("commit with push_on_commit: %v\n%s", err, errs.String())
	}
	if got := strings.TrimSpace(mustGit(st.Root, "ls-remote", "origin", "HEAD")); got == "" {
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
