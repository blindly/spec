package cmdreview

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func TestInSystem(t *testing.T) {
	cfg := config.DefaultConfig()
	cases := []struct {
		typ, status string
		archived    bool
		want        bool
	}{
		{"feature", "implemented", false, true},
		{"project", "implemented", false, true},
		{"feature", "accepted", false, false},
		{"feature", "deprecated", false, false},
		{"adr", "accepted", false, true},
		{"adr", "proposed", false, false},
		{"adr", "deprecated", false, false},
		{"imported", "accepted", false, true},
		{"imported", "rejected", false, false},
		{"idea", "refined", false, false},
		{"feature", "implemented", true, false},
	}
	for _, c := range cases {
		s := spec.Spec{Meta: map[string][]string{"type": {c.typ}, "status": {c.status}}, Archived: c.archived}
		if got := git.SystemSpec(cfg, s); got != c.want {
			t.Fatalf("%s/%s archived=%v: got %v", c.typ, c.status, c.archived, got)
		}
	}
}

func TestLastChangedUsesGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	st := testutil.SetupFiles(t)
	committed := testutil.FeatureWithStatus(t, st, "committed", "implemented")
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = st.Root
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2020-01-02T03:04:05Z", "GIT_AUTHOR_DATE=2020-01-02T03:04:05Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q")
	runGit("add", ".")
	runGit("commit", "-q", "-m", "init")
	untracked := testutil.FeatureWithStatus(t, st, "untracked", "implemented")
	dates := LastChanged(st, git.Load(st.Root), st.Specs())
	if got := dates[st.Get(committed).Path]; got != "2020-01-02" {
		t.Fatalf("committed spec: got %q, want git commit date", got)
	}
	if got := dates[st.Get(untracked).Path]; got != time.Now().Format("2006-01-02") {
		t.Fatalf("untracked spec should fall back to mtime, got %q", got)
	}
}
