package testutil

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// BuildSpec builds the real CLI from the current module, even when the
// caller's test binary runs in an internal package. Call before changing
// the test's HOME or working directory.
func BuildSpec(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "spec")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if data, err := exec.Command("go", "build", "-o", bin, "github.com/blindly/spec").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, data)
	}
	return bin
}
