package cmdskill_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestStatusAvailableCount(t *testing.T) {
	repofixture.Setup(t)
	repofixture.WriteLibrarySkill(t, "spare", testutil.SimpleSkill("spare", "x"))
	var out bytes.Buffer
	if err := cmdreport.CmdStatus(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 available") {
		t.Fatalf("status missing available count:\n%s", out.String())
	}
}

func TestStatusImplicitGlobalSpecSkill(t *testing.T) {
	repofixture.Setup(t)
	var out bytes.Buffer
	if err := cmdreport.CmdStatus(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Skills: 3 managed, 0 local, 0 available\n") {
		t.Fatalf("expected all skill installs to be current:\n%s", out.String())
	}
}

func statusOutput(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmdreport.CmdStatus(&out, io.Discard); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// TASK-010: global sync installs library-source links for globally-enabled
// skills; check --global inside a repo with a same-named repo-owned skill
// must accept that state — the library is canonical at global scope, and
// repo shadowing applies only to repo-scope installs.
func TestGlobalSyncCheckAgreeForRepoShadowedSkill(t *testing.T) {
	st := repofixture.Setup(t)
	repofixture.WriteRepoSkill(t, st, "orbitskill", testutil.SimpleSkill("orbitskill", "repo version"))
	repofixture.WriteLibrarySkill(t, "orbitskill", testutil.SimpleSkill("orbitskill", "library version"))
	testutil.WriteGlobalConfig(t, "agent: claude\nskills: [orbitskill]\n")

	if err := cmdskill.CmdSkillGlobal(io.Discard, io.Discard, "sync", "", false, true); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	dst := filepath.Join(home, ".claude", "skills", "orbitskill")
	tg, err := os.Readlink(dst)
	if err != nil {
		t.Fatalf("global install is not a symlink: %v", err)
	}
	if tg != cmdskill.LibrarySkillDir("orbitskill") {
		t.Fatalf("global install links to %q, want library %q", tg, cmdskill.LibrarySkillDir("orbitskill"))
	}

	// the loop: before the fix, check --global rejected exactly the state
	// sync --global just wrote (it expected a link to the repo-owned source)
	var out bytes.Buffer
	if err := cmdcheck.CmdCheckScoped(&out, io.Discard, repo.CheckGlobal); err != nil {
		t.Fatalf("check --global rejects the state sync --global wrote: %v\n%s", err, out.String())
	}
}

func TestStatusOverlappingRepoGlobalSkillCurrent(t *testing.T) {
	cmdskill.TestAccessSetupOverlappingRepoGlobalSkill(t)
	out := statusOutput(t)
	if !strings.Contains(out, "Skills: 3 managed, 1 local, 0 available\n") {
		t.Fatalf("expected overlapping repo/global installs to be current:\n%s", out)
	}
}

func TestStatusOverlappingRepoGlobalSkillRepoScopeMissing(t *testing.T) {
	st, _ := cmdskill.TestAccessSetupOverlappingRepoGlobalSkill(t)
	if out := statusOutput(t); strings.Contains(out, "stale/missing") {
		t.Fatalf("setup should start current:\n%s", out)
	}
	if err := os.RemoveAll(filepath.Join(st.Root, ".claude", "skills", "orbitskill")); err != nil {
		t.Fatal(err)
	}
	out := statusOutput(t)
	if !strings.Contains(out, ", 1 stale/missing") {
		t.Fatalf("missing repo-scope install should count once:\n%s", out)
	}
}

func TestStatusOverlappingRepoGlobalSkillGlobalScopeStale(t *testing.T) {
	_, home := cmdskill.TestAccessSetupOverlappingRepoGlobalSkill(t)
	if out := statusOutput(t); strings.Contains(out, "stale/missing") {
		t.Fatalf("setup should start current:\n%s", out)
	}
	dst := filepath.Join(home, ".claude", "skills", "orbitskill")
	testutil.MaterializeInstall(t, dst)
	if err := os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("local global edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := statusOutput(t)
	if !strings.Contains(out, ", 1 stale/missing") {
		t.Fatalf("stale global-scope install should count once:\n%s", out)
	}
}
