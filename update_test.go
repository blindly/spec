package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// update selection: the newest release may be a broken tag (workflow's
// VERSION check failed → no assets) — update must fall through to the
// newest release that actually carries the platform asset.
func TestReleaseTagSkipsIncompleteReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[
			{"tag_name":"v1.0.0-build-999999","assets":[]},
			{"tag_name":"v1.0.0-build-999998","draft":true,"assets":[{"name":"spec-linux-amd64","browser_download_url":"x"}]},
			{"tag_name":"v1.0.0-build-999997","assets":[{"name":"spec-linux-amd64","browser_download_url":"x"}]}
		]`)
	}))
	defer srv.Close()
	old := releasesAPI
	releasesAPI = srv.URL
	defer func() { releasesAPI = old }()

	rel, skipped, err := releaseTag(context.Background(), "", "spec-linux-amd64")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Tag != "v1.0.0-build-999997" {
		t.Fatalf("want the first release carrying the asset, got %s", rel.Tag)
	}
	if len(skipped) != 1 || skipped[0] != "v1.0.0-build-999999" {
		t.Fatalf("want the empty release reported as skipped (draft is silent): %v", skipped)
	}
}

// An explicit tag request stays strict — that release or an error, no
// falling through to older releases.
func TestReleaseTagExplicitStrict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v1.0.0-build-999999","assets":[]}`)
	}))
	defer srv.Close()
	old := releasesAPI
	releasesAPI = srv.URL
	defer func() { releasesAPI = old }()

	rel, _, err := releaseTag(context.Background(), "v1.0.0-build-999999", "spec-linux-amd64")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Tag != "v1.0.0-build-999999" {
		t.Fatalf("explicit tag should return exactly it, got %s", rel.Tag)
	}
}

func TestPostUpdateRepoSyncNotePointsAtFindings(t *testing.T) {
	// Build before setupRepo redirects HOME: the build cache lives there.
	bin := filepath.Join(t.TempDir(), "spec")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, data)
	}

	st := setupRepo(t)
	writeLibrarySkill(t, "review", simpleSkill("review", "v1"))
	if err := cmdSkill(io.Discard, io.Discard, []string{"use", "review"}); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(st.Root, ".devin", "skills", "review")
	materializeInstall(t, installed)
	if err := os.WriteFile(filepath.Join(installed, "SKILL.md"), []byte("hand edit"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	resyncAfterUpdate(bin, &out, &errOut, false)
	if !strings.Contains(errOut.String(), "note: 'spec sync' did not fully sync — see the findings above") {
		t.Fatalf("post-update note should point at sync findings:\n%s", errOut.String())
	}
	if strings.Contains(errOut.String(), "run it to resolve") {
		t.Fatalf("post-update note suggests a plain rerun cannot resolve clobber protection:\n%s", errOut.String())
	}
	if !strings.Contains(out.String(), "inspect: spec skill diff review") {
		t.Fatalf("sync finding should point at diff inspection:\n%s", out.String())
	}
}

// TASK-033: the post-update repo resync refreshes skill/pointer state but
// must never write git hooks into the cwd repo — hooks install via
// explicit `spec sync`/`spec init` only.
func TestPostUpdateResyncSkipsHooks(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "spec")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, data)
	}
	st := setupRepo(t)
	gitInit(t, st)

	var out, errOut bytes.Buffer
	resyncAfterUpdate(bin, &out, &errOut, false)
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push"} {
		if _, err := os.Stat(filepath.Join(st.Root, ".git", "hooks", name)); !os.IsNotExist(err) {
			t.Fatalf("update resync installed %s hook:\n%s\n%s", name, out.String(), errOut.String())
		}
	}
}
