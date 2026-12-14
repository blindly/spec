// Package testutil holds helpers shared across the root package-main tests.
// It depends only on internal/spec so it can be imported from any test in
// the module without pulling in CLI command code.
package testutil

import (
	"os"
	"path/filepath"
	"testing"

	spec "github.com/blindly/spec/internal/spec"
)

// SetHome points both $HOME (unix) and %USERPROFILE% (Windows) at dir.
// os.UserHomeDir ignores HOME on Windows, so both are set.
func SetHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOMEDRIVE", "")
	t.Setenv("HOMEPATH", "")
}

// WriteFile writes content to rel (slash-separated) under st.Root, creating
// parent directories, and fails the test on error.
func WriteFile(t *testing.T, st spec.Store, rel, content string) {
	t.Helper()
	p := filepath.Join(st.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Slurp returns the file's contents, or "" on error.
func Slurp(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}
