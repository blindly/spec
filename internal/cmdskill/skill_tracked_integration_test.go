package cmdskill_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestCheckWarnsOnTrackedGeneratedSkills(t *testing.T) {
	st := repofixture.Setup(t)
	commit := testutil.GitInit(t, st)
	p := filepath.Join(st.Root, ".agents", "skills", "spec", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("# skill\n"), 0o644)
	if out, err := git.Run(st.Root, "add", "-f", "--", ".agents/skills/spec/SKILL.md"); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
	commit("track install")

	var buf bytes.Buffer
	// check must warn (printed) but not fail on this condition alone.
	_ = cmdcheck.CmdCheck(&buf, &bytes.Buffer{})
	if !strings.Contains(buf.String(), "tracked file(s) under generated skill target") {
		t.Fatalf("check did not warn about tracked install:\n%s", buf.String())
	}
}
