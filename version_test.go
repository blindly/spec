package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A tag-push failure happens after the release commit and local tag exist.
// Rerunning release must resume that exact release instead of minting a new
// stamp or refusing merely because the local tag exists.
func TestSpecReleaseRetriesFailedTagPush(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX pre-receive hook script")
	}
	st := setupRepo(t)
	commit := gitInit(t, st)
	writeFile(t, st, "VERSION", "9.25.01-build-010000\n")
	commit("chore: baseline")
	addTestOrigin(t, st)
	cfg, _ := os.ReadFile(filepath.Join(st.Root, ".spec", "config.yml"))
	writeFile(t, st, ".spec/config.yml", string(cfg)+"\nrelease: true\n")
	commit("chore: enable release")

	remoteURL := strings.TrimSpace(mustGit(st.Root, "remote", "get-url", "origin"))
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
	err := cmdRelease(&out, &errs, nil)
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
	if err := cmdRelease(&out, &errs, nil); err != nil {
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
