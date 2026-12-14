package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkTarget(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	insideDst := filepath.Join(root, "targets", "a", "skill")
	outsideDst := filepath.Join(t.TempDir(), "skill")

	got, ok := LinkTarget(root, insideDst, srcDir, "repo")
	if !ok {
		t.Fatal("repo source inside root should link")
	}
	if want := filepath.Join("..", "..", "src"); got != want {
		t.Fatalf("relative link = %q, want %q", got, want)
	}
	got, ok = LinkTarget(root, outsideDst, srcDir, "repo")
	if !ok || !filepath.IsAbs(got) {
		t.Fatalf("repo source outside root = %q, %v; want absolute", got, ok)
	}
	if _, ok := LinkTarget(root, insideDst, "", "built-in"); ok {
		t.Fatal("built-in without a dir must not link")
	}
	got, ok = LinkTarget(root, outsideDst, srcDir, "library")
	if !ok || !filepath.IsAbs(got) {
		t.Fatalf("library source = %q, %v; want absolute", got, ok)
	}
}

func TestInstallStatusAndInstall(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	dst := filepath.Join(root, "targets", "skill")
	files := map[string][]byte{"SKILL.md": []byte("---\ndescription: x\n---\n")}
	if err := WriteTree(srcDir, files); err != nil {
		t.Fatal(err)
	}
	if got := InstallStatus(root, dst, srcDir, "repo", files); got != "missing" {
		t.Fatalf("missing status = %q", got)
	}
	kind, err := Install(root, dst, srcDir, "repo", files)
	if err != nil {
		t.Fatal(err)
	}
	if kind != "linked" {
		t.Fatalf("install kind = %q, want linked", kind)
	}
	if got := InstallStatus(root, dst, srcDir, "repo", files); got != "current" {
		t.Fatalf("linked status = %q, want current", got)
	}
	// Copy install with no source dir exercises the copy/status paths.
	copyDst := filepath.Join(root, "copies", "skill")
	if kind, err := Install(root, copyDst, "", "built-in", files); err != nil || kind != "copied" {
		t.Fatalf("copy install = %q, %v", kind, err)
	}
	if got := InstallStatus(root, copyDst, "", "built-in", files); got != "current" {
		t.Fatalf("copy status = %q, want current", got)
	}
	if err := os.WriteFile(filepath.Join(copyDst, "SKILL.md"), []byte("differs"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := InstallStatus(root, copyDst, "", "built-in", files); got != "stale" {
		t.Fatalf("stale status = %q, want stale", got)
	}
}
