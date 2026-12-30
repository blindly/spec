// Package testutil holds fixtures and helpers shared across Go test binaries.
// The helpers here do not depend on the command packages; tests needing
// managed skill initialization use the separate repofixture package.
package testutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/blindly/spec/internal/buildinfo"
	"github.com/blindly/spec/internal/repo"
	spec "github.com/blindly/spec/internal/spec"
)

// SetHome points both $HOME (unix) and %USERPROFILE% (Windows) at dir.
// os.UserHomeDir ignores HOME on Windows, so both are set. APPDATA is
// sandboxed too: Devin's Windows skill dir resolves from it, and the real
// value would leak installs into the shared runner profile.
func SetHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOMEDRIVE", "")
	t.Setenv("HOMEPATH", "")
	t.Setenv("APPDATA", filepath.Join(dir, "AppData", "Roaming"))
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

func repoTempDir(t *testing.T) string {
	t.Helper()
	if base := repoTempBase(); base != "" {
		if dir, err := os.MkdirTemp(base, "spec-test-"); err == nil {
			t.Cleanup(func() {
				if err := os.RemoveAll(dir); err != nil {
					t.Errorf("remove temp repo: %v", err)
				}
			})
			return dir
		}
	}
	return t.TempDir()
}

// SetupRepoDir creates a temp dir canonicalized for path comparisons, points
// HOME/XDG at it, chdirs into it, and returns the root. It deliberately does
// no spec initialization so callers can choose the setup they need.
func SetupRepoDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(repoTempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	SetHome(t, filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".xdg"))
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	return dir
}

// SetupRepo initializes a temporary repository using the caller's initializer.
func SetupRepo(t *testing.T, initialize func() error) spec.Store {
	t.Helper()
	dir := SetupRepoDir(t)
	if err := initialize(); err != nil {
		t.Fatal(err)
	}
	return spec.Store{Root: dir}
}

// Command package test binaries do not link main's embedded release stamp.
func init() {
	if buildinfo.Stamp == "" {
		buildinfo.Stamp = "1.26.12-build-181008"
	}
}

// SetupFiles creates an isolated repository with default config, facts, and
// spec directories. Use the full repofixture.Setup for tests that need the
// managed skill installs or other files produced by the init command.
func SetupFiles(t *testing.T) spec.Store {
	t.Helper()
	return SetupRepo(t, repo.InitFiles)
}
