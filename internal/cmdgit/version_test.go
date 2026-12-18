package cmdgit

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/testutil"
)

// FEAT-039: a VERSION file opts a repo into stamping; spec commit
// refreshes it and spec release tags it.
var stampRe = regexp.MustCompile(`^1\.\d{2}\.\d{2}-build-\d{6}$`)

func TestSpecCommitStampsVersion(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "VERSION", "1.25.01-build-010000\n")
	testutil.WriteFile(t, st, "a.txt", "x")
	commit("chore: baseline")

	testutil.WriteFile(t, st, "a.txt", "y")
	var out, errs bytes.Buffer
	if err := CmdCommit(&out, &errs, []string{"-m", "chore: change"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(st.Root, "VERSION"))
	if err != nil || !stampRe.MatchString(strings.TrimSpace(string(data))) {
		t.Fatalf("VERSION not stamped: %q %v", data, err)
	}
	if files := git.Must(st.Root, "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "VERSION") {
		t.Fatalf("VERSION did not ride the commit: %s", files)
	}

	// version_stamp: false opts the repo back out
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"\nversion_stamp: false\n")
	before := string(data)
	testutil.WriteFile(t, st, "a.txt", "z")
	out.Reset()
	if err := CmdCommit(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(filepath.Join(st.Root, "VERSION")); string(after) != before {
		t.Fatalf("version_stamp: false still stamped: %s", after)
	}
}

func TestSpecRelease(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "VERSION", "9.25.01-build-010000\n")
	commit("chore: baseline")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("config", "user.name", "t")
	run("config", "user.email", "t@t")
	remote := filepath.Join(t.TempDir(), "r.git")
	run("init", "--bare", remote)
	run("remote", "add", "origin", remote)

	var out, errs bytes.Buffer
	// release is off until the repo opts in
	if err := CmdRelease(&out, &errs, nil); err == nil || !strings.Contains(err.Error(), "release: true") {
		t.Fatalf("want not-enabled refusal: %v", err)
	}
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"\nrelease: true\n")
	commit("chore: enable release")

	// dirty tree refuses — the release commit must be VERSION-only
	testutil.WriteFile(t, st, "a.txt", "uncommitted")
	if err := CmdRelease(&out, &errs, nil); err == nil || !strings.Contains(err.Error(), "spec commit first") {
		t.Fatalf("want dirty-tree refusal: %v", err)
	}
	run("clean", "-f", "a.txt")

	if err := CmdRelease(&out, &errs, nil); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(st.Root, "VERSION"))
	stamp := strings.TrimSpace(string(data))
	if !regexp.MustCompile(`^9\.\d{2}\.\d{2}-build-\d{6}$`).MatchString(stamp) {
		t.Fatalf("VERSION not stamped: %q", stamp)
	}
	if msg := strings.TrimSpace(testutil.LastCommitMsg(t, st)); msg != "chore: bump "+stamp {
		t.Fatalf("release commit: %q", msg)
	}
	if files := strings.TrimSpace(git.Must(st.Root, "show", "--name-only", "--format=", "HEAD")); files != "VERSION" {
		t.Fatalf("release commit not VERSION-only: %s", files)
	}
	if !strings.Contains(git.Must(st.Root, "ls-remote", "--tags", "origin"), "refs/tags/v"+stamp) {
		t.Fatal("tag not pushed")
	}

	// a second release on the same minute re-tags — must refuse
	if err := CmdRelease(&out, &errs, nil); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("want existing-tag refusal: %v", err)
	}
}

func TestSpecReleaseSkipsIncompatibleManagedHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX hook scripts")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "VERSION", "1.25.01-build-010000\n")
	commit("chore: baseline")
	addTestOrigin(t, st)
	installIncompatibleSpecHook(t, st)
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"\nrelease: true\n")
	commit("chore: enable release")

	if err := CmdRelease(io.Discard, io.Discard, nil); err != nil {
		t.Fatalf("release must not depend on the hook trampoline binary: %v", err)
	}
}

func TestSpecReleaseRunsCoverageGateBeforeSideEffects(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "VERSION", "1.25.01-build-010000\n")
	commit("chore: baseline")
	addTestOrigin(t, st)
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"\nrelease: true\n")
	commit("chore: enable release")
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	commit("code only")

	beforeVersion, _ := os.ReadFile(filepath.Join(st.Root, "VERSION"))
	beforeHead := strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD"))
	var out, errs bytes.Buffer
	if err := CmdRelease(&out, &errs, nil); err == nil || !strings.Contains(err.Error(), "push blocked") {
		t.Fatalf("unattested release should refuse before pushing: %v\n%s", err, errs.String())
	}
	afterVersion, _ := os.ReadFile(filepath.Join(st.Root, "VERSION"))
	if string(afterVersion) != string(beforeVersion) {
		t.Fatal("refused release must not restamp VERSION")
	}
	if head := strings.TrimSpace(git.Must(st.Root, "rev-parse", "HEAD")); head != beforeHead {
		t.Fatal("refused release must not create the bump commit")
	}
}

// A tag-push failure happens after the release commit and local tag exist.
// Rerunning release must resume that exact release instead of minting a new
// stamp or refusing merely because the local tag exists.
func TestSpecReleaseRetriesFailedTagPush(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX pre-receive hook script")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "VERSION", "9.25.01-build-010000\n")
	commit("chore: baseline")
	addTestOrigin(t, st)
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	testutil.WriteFile(t, st, ".spec/config.yml", string(cfg)+"\nrelease: true\n")
	commit("chore: enable release")

	remoteURL := strings.TrimSpace(git.Must(st.Root, "remote", "get-url", "origin"))
	hook := filepath.Join(remoteURL, "hooks", "pre-receive")
	rejectTags := `#!/bin/sh
while read old new ref; do
    case "$ref" in
        refs/tags/*) echo "tag rejected by test" >&2; exit 1 ;;
    esac
done
exit 0
`
	if err := os.WriteFile(hook, []byte(rejectTags), 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer
	err := CmdRelease(&out, &errs, nil)
	if err == nil || !strings.Contains(err.Error(), "rerun spec release") {
		t.Fatalf("first release should fail with retry guidance: %v\n%s", err, errs.String())
	}
	data, _ := os.ReadFile(filepath.Join(st.Root, "VERSION"))
	stamp := strings.TrimSpace(string(data))
	if localTagTarget(st.Root, "v"+stamp) == "" {
		t.Fatal("failed tag push should leave the local tag for retry")
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errs.Reset()
	if err := CmdRelease(&out, &errs, nil); err != nil {
		t.Fatalf("retry should resume the failed tag push: %v\n%s", err, errs.String())
	}
	if !strings.Contains(out.String(), "reusing local tag v"+stamp) ||
		!strings.Contains(out.String(), "released v"+stamp) {
		t.Fatalf("retry should reuse and release the same tag:\n%s", out.String())
	}
	if data2, _ := os.ReadFile(filepath.Join(st.Root, "VERSION")); strings.TrimSpace(string(data2)) != stamp {
		t.Fatalf("retry minted a new stamp: got %q want %q", data2, stamp)
	}
	published, err := remoteTagExists(st.Root, "origin", "v"+stamp)
	if err != nil || !published {
		t.Fatalf("tag not published after retry: %v exists=%v", err, published)
	}
}
