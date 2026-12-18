package cmdspec

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

const preAcceptPreparingHook = `import os
from pathlib import Path

root = Path(os.environ["SPEC_REPO_ROOT"])
targets = os.environ["SPEC_ACCEPT_TARGETS"]
with (root / "accept-hook-runs.txt").open("a") as runs:
    runs.write(targets + "\n")
(root / "accept-hook-env.txt").write_text(
    "cwd=" + os.getcwd() + "\n"
    + "root=" + str(root) + "\n"
    + "targets=" + targets + "\n"
    + "skill=" + os.environ["SPEC_SKILL_DIR"] + "\n"
    + "apply_present=" + str("SPEC_APPLY_TARGETS" in os.environ) + "\n"
)
for spec in (root / "specs" / "features").glob("*.md"):
    spec.write_text(spec.read_text().replace("TODO", "resolved by hook"))
`

func writePreAcceptConfig(t *testing.T, st spec.Store, skill string) {
	t.Helper()
	testutil.WriteFile(t, st, ".spec/config.yml", "skills: ["+skill+"]\npre_accept_skills: ["+skill+"]\n")
}

func TestPreAcceptHookPreparesTargetsOnce(t *testing.T) {
	st := repofixture.Setup(t)
	hookDir := writePreApplyHookSkill(t, "acceptskill", preAcceptPreparingHook)
	writePreAcceptConfig(t, st, "acceptskill")
	first := testutil.FeatureWithStatus(t, st, "first unfinished", "proposed")
	second := testutil.FeatureWithStatus(t, st, "second unfinished", "draft")
	testutil.WriteBody(t, st, first, testutil.PlaceholderFeatureBody())
	testutil.WriteBody(t, st, second, testutil.PlaceholderFeatureBody())
	t.Setenv("SPEC_REPO_ROOT", "wrong")
	t.Setenv("SPEC_APPLY_TARGETS", "wrong")
	t.Setenv("SPEC_ACCEPT_TARGETS", "wrong")
	t.Setenv("SPEC_SKILL_DIR", "wrong")

	var out, errs bytes.Buffer
	if err := CmdAccept(&out, &errs, []string{first, second}); err != nil {
		t.Fatalf("accept with pre-accept hook failed: %v\n%s\nstderr:\n%s", err, out.String(), errs.String())
	}
	for _, id := range []string{first, second} {
		if got := st.Get(id).Status(); got != "accepted" {
			t.Fatalf("%s not accepted: %s", id, got)
		}
		if !strings.Contains(st.Get(id).Body, "resolved by hook") {
			t.Fatalf("%s accepted without hook-prepared content", id)
		}
	}

	env := testutil.ReadTextFile(t, filepath.Join(st.Root, "accept-hook-env.txt"))
	wantDir, err := filepath.EvalSymlinks(hookDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"cwd=" + wantDir,
		"root=" + st.Root,
		"targets=" + first + "," + second,
		"skill=" + wantDir,
		"apply_present=False",
	} {
		if !strings.Contains(env, want) {
			t.Fatalf("hook environment missing %q:\n%s", want, env)
		}
	}
	runs := strings.TrimSpace(testutil.ReadTextFile(t, filepath.Join(st.Root, "accept-hook-runs.txt")))
	if runs != first+","+second {
		t.Fatalf("hook did not run exactly once with both targets: %q", runs)
	}
	pre := strings.Index(out.String(), "── pre-accept acceptskill")
	accepted := strings.Index(out.String(), first+": proposed → accepted")
	if pre < 0 || accepted < 0 || pre > accepted {
		t.Fatalf("hook did not run before acceptance:\n%s", out.String())
	}
}

func TestPreAcceptHookFailurePreventsStatusWrites(t *testing.T) {
	st := repofixture.Setup(t)
	writePreApplyHookSkill(t, "acceptskill", "raise SystemExit(3)\n")
	writePreAcceptConfig(t, st, "acceptskill")
	first := testutil.FeatureWithStatus(t, st, "first", "proposed")
	second := testutil.FeatureWithStatus(t, st, "second", "draft")

	var out, errs bytes.Buffer
	err := CmdAccept(&out, &errs, []string{first, second})
	if err == nil || !strings.Contains(err.Error(), "pre-accept skill acceptskill failed") {
		t.Fatalf("expected pre-accept failure, got %v\n%s", err, out.String())
	}
	for _, id := range []string{first, second} {
		if got := st.Get(id).Status(); got == "accepted" {
			t.Fatalf("%s accepted despite hook failure", id)
		}
	}
	if strings.Contains(out.String(), "→ accepted") {
		t.Fatalf("accept output claims a status write despite hook failure:\n%s", out.String())
	}
}

func TestPreAcceptMissingSkillPreventsStatusWrites(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: [missing]\n")
	id := testutil.FeatureWithStatus(t, st, "prepared", "proposed")

	var out, errs bytes.Buffer
	err := CmdAccept(&out, &errs, []string{id})
	if err == nil || !strings.Contains(err.Error(), `pre-accept skill "missing" not found`) {
		t.Fatalf("expected missing skill error, got %v\n%s", err, out.String())
	}
	if got := st.Get(id).Status(); got != "proposed" {
		t.Fatalf("status changed despite missing hook: %s", got)
	}
}

// A repository can opt into the managed global readiness hook with
// pre_accept_skills alone — no skills: entry or repo-owned copy is needed.
func TestPreAcceptManagedSpecReadyHook(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: [spec-ready]\n")
	specID, err := st.Create("feature", "managed ready accept", "# managed ready accept\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"proposed"}, "covers": {"hooktest.go"}})
	if err != nil {
		t.Fatal(err)
	}
	// Keep the test hermetic: the hook's validation subprocess uses this
	// root-local spec command rather than whichever spec happens to be on PATH.
	if err := os.WriteFile(filepath.Join(st.Root, "spec"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer
	if err := CmdAccept(&out, &errs, []string{specID.ID()}); err != nil {
		t.Fatalf("managed spec-ready accept failed: %v\n%s\nstderr:\n%s", err, out.String(), errs.String())
	}
	if !strings.Contains(out.String(), "── pre-accept spec-ready") || !strings.Contains(out.String(), "OK    pre-accept spec-ready") {
		t.Fatalf("managed spec-ready hook did not run:\n%s", out.String())
	}
	if got := st.Get(specID.ID()).Status(); got != "accepted" {
		t.Fatalf("spec not accepted after readiness gate passed: %s", got)
	}
}

func TestPreAcceptManagedSpecReadyRejectsUnreadySpec(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: [spec-ready]\n")
	specID, err := st.Create("feature", "unready accept", "# unready accept\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"proposed"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.Root, "spec"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer
	err = CmdAccept(&out, &errs, []string{specID.ID()})
	if err == nil || !strings.Contains(err.Error(), "pre-accept skill spec-ready failed") {
		t.Fatalf("expected spec-ready accept failure, got %v\n%s", err, out.String())
	}
	if !strings.Contains(errs.String(), "no covers: declaration") {
		t.Fatalf("gate failure detail missing from stderr:\n%s", errs.String())
	}
	if got := st.Get(specID.ID()).Status(); got != "proposed" {
		t.Fatalf("unready spec status changed: %s", got)
	}
}

func TestPreAcceptSkipsHookWhenNothingCanTransition(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_accept_skills: [missing]\n")
	id := testutil.FeatureWithStatus(t, st, "already", "accepted")

	var out, errs bytes.Buffer
	if err := CmdAccept(&out, &errs, []string{id}); err != nil {
		t.Fatalf("already accepted spec should not resolve hooks: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "already accepted") {
		t.Fatalf("missing already-accepted note:\n%s", out.String())
	}
}

func TestPreAcceptHookReceivesOnlyTransitionCandidates(t *testing.T) {
	st := repofixture.Setup(t)
	writePreApplyHookSkill(t, "acceptskill", preAcceptPreparingHook)
	writePreAcceptConfig(t, st, "acceptskill")
	valid := testutil.FeatureWithStatus(t, st, "valid", "proposed")
	done := testutil.FeatureWithStatus(t, st, "done", "implemented")

	var out, errs bytes.Buffer
	err := CmdAccept(&out, &errs, []string{"FEAT-999", done, valid})
	if err == nil || !strings.Contains(err.Error(), "2 spec(s) not accepted") {
		t.Fatalf("expected per-id failures with valid candidate still processed: %v\n%s", err, out.String())
	}
	if got := st.Get(valid).Status(); got != "accepted" {
		t.Fatalf("valid candidate not accepted: %s", got)
	}
	env := testutil.ReadTextFile(t, filepath.Join(st.Root, "accept-hook-env.txt"))
	if !strings.Contains(env, "targets="+valid+"\n") {
		t.Fatalf("hook received non-candidates:\n%s", env)
	}
}

func TestPreAcceptHookRemovalFailsAccept(t *testing.T) {
	st := repofixture.Setup(t)
	writePreApplyHookSkill(t, "acceptskill", `import os
from pathlib import Path
root = Path(os.environ["SPEC_REPO_ROOT"])
targets = os.environ["SPEC_ACCEPT_TARGETS"]
for spec in (root / "specs" / "features").glob("*.md"):
    if targets in spec.name:
        spec.unlink()
`)
	writePreAcceptConfig(t, st, "acceptskill")
	id := testutil.FeatureWithStatus(t, st, "removed", "proposed")

	var out, errs bytes.Buffer
	err := CmdAccept(&out, &errs, []string{id})
	if err == nil || !strings.Contains(out.String(), "removed by pre-accept hook") {
		t.Fatalf("expected removal failure, got %v\n%s", err, out.String())
	}
}
