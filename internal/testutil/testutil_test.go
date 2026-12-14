package testutil

import (
	"os"
	"path/filepath"
	"testing"

	spec "github.com/blindly/spec/internal/spec"
)

func TestWriteFileAndSlurp(t *testing.T) {
	root := t.TempDir()
	st := spec.Store{Root: root}
	WriteFile(t, st, "specs/features/a.md", "hello")
	got := Slurp(filepath.Join(root, "specs", "features", "a.md"))
	if got != "hello" {
		t.Fatalf("Slurp=%q", got)
	}
}

func TestSetHome(t *testing.T) {
	dir := t.TempDir()
	SetHome(t, dir)
	if os.Getenv("HOME") != dir || os.Getenv("USERPROFILE") != dir {
		t.Fatalf("HOME=%q USERPROFILE=%q", os.Getenv("HOME"), os.Getenv("USERPROFILE"))
	}
}
