package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/blindly/spec/internal/spec"
)

func LastCommitMsg(t *testing.T, st spec.Store) string {
	t.Helper()
	b, err := exec.Command("git", "-C", st.Root, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// GitInit makes st.Root a git repo and returns a commit function that
// commits everything with a distinct, fixed date per commit.
func GitInit(t *testing.T, st spec.Store) func(msg string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	n := 0
	run := func(env []string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = st.Root
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run(nil, "init", "-q")
	// repo-local identity: spec commit/release run plain `git commit`
	// under ambient config — CI has no global gitconfig to borrow
	run(nil, "config", "user.name", "t")
	run(nil, "config", "user.email", "t@t")
	return func(msg string) {
		t.Helper()
		n++
		date := fmt.Sprintf("2020-01-%02dT12:00:00Z", n)
		run(nil, "add", "-A")
		run([]string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}, "commit", "-q", "--allow-empty", "-m", msg)
	}
}

// Git runs one git command in st.Root, failing the test on error.
func Git(t *testing.T, st spec.Store, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", st.Root}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
