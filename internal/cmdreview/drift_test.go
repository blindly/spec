package cmdreview

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func driftOf(t *testing.T, st spec.Store, id string) *git.Info {
	t.Helper()
	g := git.Load(st.Root)
	if g == nil {
		t.Fatal("not a git repo")
	}
	return g.Drift(*st.Get(id))
}

func TestDriftIgnoresSharedPlumbingFiles(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	// hub.go is covered by 5 specs — shared plumbing, not a staleness signal
	a := testutil.LiveFeature(t, st, "A", "hub.go", "a.go")
	for _, title := range []string{"B", "C", "D", "E"} {
		testutil.LiveFeature(t, st, title, "hub.go")
	}
	testutil.WriteFile(t, st, "hub.go", "v1\n")
	testutil.WriteFile(t, st, "a.go", "v1\n")
	commit("specs and code")
	testutil.WriteFile(t, st, "hub.go", "v2\n")
	commit("change shared file")
	if d := driftOf(t, st, a.ID()); d != nil {
		t.Fatalf("shared-file change flagged %s: %v", a.ID(), d.Files)
	}
	// a change to a spec-specific file still flags — and the shared file
	// isn't listed among the changes
	testutil.WriteFile(t, st, "a.go", "v2\n")
	commit("change specific file")
	d := driftOf(t, st, a.ID())
	if d == nil || !git.ContainsStr(d.Files, "a.go") {
		t.Fatalf("specific change not flagged: %+v", d)
	}
	if git.ContainsStr(d.Files, "hub.go") {
		t.Fatalf("shared file reported as changed: %v", d.Files)
	}

	// inferCovers won't add a shared file to a new spec's covers
	f := testutil.LiveFeature(t, st, "fresh")
	testutil.WriteFile(t, st, "hub.go", "v3\n")
	testutil.WriteFile(t, st, "other.go", "v1\n")
	commit("fresh spec + shared churn")
	got := git.LoadFull(st.Root).InferCovers(*st.Get(f.ID()))
	if git.ContainsStr(got, "hub.go") || !git.ContainsStr(got, "other.go") {
		t.Fatalf("inferCovers: %v", got)
	}

	// post-apply coverage tracking skips shared files too
	var buf bytes.Buffer
	TrackCoverage(&buf, st, config.LoadConfig(st.Root), f.ID(), []string{"hub.go", "z.go"}, true)
	got = st.Get(f.ID()).Field("covers")
	if git.ContainsStr(got, "hub.go") || !git.ContainsStr(got, "z.go") {
		t.Fatalf("trackCoverage: %v", got)
	}
}

func TestCoverMatches(t *testing.T) {
	cases := []struct {
		pattern, file string
		want          bool
	}{
		{"web.go", "web.go", true},
		{"web.go", "webby.go", false},
		{"internal/web/", "internal/web/x.go", true},
		{"internal/web/", "internal/webx/x.go", false},
		{"*.go", "web.go", true},
		{"cmd/*.go", "cmd/a.go", true},
		{"cmd/*.go", "cmd/sub/a.go", false},
	}
	for _, c := range cases {
		if got := git.CoverMatches(c.pattern, c.file); got != c.want {
			t.Fatalf("%q vs %q: got %v", c.pattern, c.file, got)
		}
	}
}

func TestIsCodeFile(t *testing.T) {
	yes := []string{"web.go", "cmd/main.go", "src/app.ts", "lib/util.py", "go.mod"}
	no := []string{"README.md", "specs/features/FEAT-001-x.md", ".spec/config.yml", ".github/workflows/ci.yml",
		"web_test.go", "src/app.test.ts", "src/app.spec.js", "tests/test_x.py", "test_util.py", "VERSION", "go.sum", "notes.txt"}
	for _, f := range yes {
		if !git.IsCodeFile(f) {
			t.Fatalf("%s should be code", f)
		}
	}
	for _, f := range no {
		if git.IsCodeFile(f) {
			t.Fatalf("%s should not be code", f)
		}
	}
}

func TestDriftDetection(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "board", "app.go", "lib/")
	testutil.WriteFile(t, st, "app.go", "package app\n")
	testutil.WriteFile(t, st, "lib/x.go", "package lib\n")
	commit("implement board")
	if d := driftOf(t, st, s.ID()); d != nil {
		t.Fatalf("spec committed with its code should be in sync: %+v", d)
	}

	// covered file changes later, without the spec → flagged
	testutil.WriteFile(t, st, "app.go", "package app\n// changed\n")
	commit("change app")
	d := driftOf(t, st, s.ID())
	if d == nil || strings.Join(d.Files, ",") != "app.go" || len(d.Commits) != 1 || d.Commits[0].Subject != "change app" {
		t.Fatalf("expected drift on app.go from 'change app': %+v", d)
	}

	// spec updated in a later commit → in sync again
	os.WriteFile(st.Get(s.ID()).Path, []byte(spec.DumpFrontmatter(s.Meta, s.Body+"\nupdated.\n")), 0o644)
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("a spec with uncommitted edits counts as being updated")
	}
	commit("update spec")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("spec updated after the code change should be in sync")
	}

	// uncommitted change in a covered directory → flagged as uncommitted
	testutil.WriteFile(t, st, "lib/y.go", "package lib\n")
	if d := driftOf(t, st, s.ID()); d == nil || len(d.Uncommitted) != 1 || d.Uncommitted[0] != "lib/y.go" {
		t.Fatalf("uncommitted covered change should flag: %+v", d)
	}
	// spec and code changed in the same commit → in sync
	os.WriteFile(st.Get(s.ID()).Path, []byte(spec.DumpFrontmatter(s.Meta, s.Body+"\nupdated again.\n")), 0o644)
	commit("code and spec together")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("same-commit spec update should be in sync")
	}
	// unrelated file → not flagged
	testutil.WriteFile(t, st, "other.go", "package other\n")
	commit("unrelated")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("uncovered file shouldn't flag")
	}
}

// Adding or changing covers: is bookkeeping, not an update to what the spec
// says — it must not hide drift (found dogfooding on this repo).
func TestCoversChangeDoesNotCountAsUpdate(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "c")
	testutil.WriteFile(t, st, "app.go", "1")
	commit("init")
	testutil.WriteFile(t, st, "app.go", "2")
	commit("change app")
	if err := CmdCovers(io.Discard, []string{"--infer", s.ID()}); err != nil {
		t.Fatal(err)
	}
	if driftOf(t, st, s.ID()) == nil {
		t.Fatal("uncommitted covers: must not count as an update")
	}
	commit("record coverage")
	if driftOf(t, st, s.ID()) == nil {
		t.Fatal("a commit that only changes covers: must not count as an update")
	}
}

// A spec covering another spec's file is flagged by prose changes to that
// file, but not by bookkeeping churn: covers: edits and verified: stamp
// rewrites on the covered spec say nothing about the covering spec.
func TestDriftIgnoresBookkeepingOnCoveredSpec(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	covered := testutil.LiveFeature(t, st, "covered spec")
	coverer := testutil.LiveFeature(t, st, "covering spec", repo.RelPath(st, covered.Path))
	commit("init")

	bumpVerified := func() {
		t.Helper()
		sp := st.Get(covered.ID())
		sp.Meta["verified"] = []string{"0000000000000000000000000000000000000001"}
		if err := spec.WriteFileAtomic(sp.Path, []byte(spec.DumpFrontmatter(sp.Meta, sp.Body)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bumpVerified()
	commit("stamp covered spec")
	if d := driftOf(t, st, coverer.ID()); d != nil {
		t.Fatalf("verified-only churn flagged covering spec: %+v", d)
	}

	sp := st.Get(covered.ID())
	sp.Meta["covers"] = []string{"unrelated.go"}
	if err := spec.WriteFileAtomic(sp.Path, []byte(spec.DumpFrontmatter(sp.Meta, sp.Body)), 0o644); err != nil {
		t.Fatal(err)
	}
	commit("covers-only edit on covered spec")
	if d := driftOf(t, st, coverer.ID()); d != nil {
		t.Fatalf("covers-only churn flagged covering spec: %+v", d)
	}

	bumpVerified()
	if d := driftOf(t, st, coverer.ID()); d != nil {
		t.Fatalf("uncommitted verified churn flagged covering spec: %+v", d)
	}
	commit("stamp covered spec again")

	testutil.EditSpecBody(t, st, covered)
	commit("prose change on covered spec")
	d := driftOf(t, st, coverer.ID())
	if d == nil || len(d.Files) != 1 || d.Files[0] != repo.RelPath(st, covered.Path) {
		t.Fatalf("prose change to covered spec should flag: %+v", d)
	}
}

func TestSystemDriftScope(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	live := testutil.LiveFeature(t, st, "live", "app.go")
	wip, _ := st.Create("feature", "wip", "# wip\n", map[string][]string{"status": {"accepted"}, "covers": {"app.go"}})
	bare := testutil.LiveFeature(t, st, "bare")
	testutil.WriteFile(t, st, "app.go", "package app\n")
	commit("init")
	testutil.WriteFile(t, st, "app.go", "package app\n// v2\n")
	commit("v2")
	stale, _, uncovered := git.Load(st.Root).SystemDrift(st, config.LoadConfig(st.Root))
	if len(stale) != 1 || stale[0].Spec.ID() != live.ID() {
		t.Fatalf("only the system spec should be checked, got %d stale", len(stale))
	}
	if len(uncovered) != 1 || uncovered[0] != bare.ID() {
		t.Fatalf("uncovered: %v", uncovered)
	}
	_ = wip
}

func TestCoversInfer(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "thing")
	testutil.WriteFile(t, st, "thing.go", "package x\n")
	testutil.WriteFile(t, st, "thing_test.go", "package x\n")
	testutil.WriteFile(t, st, "README.md", "# r\n")
	commit("implement thing")
	// a newer spec-only change makes the thing.go co-change older → weak
	testutil.EditSpecBody(t, st, s)
	commit("refine spec")
	testutil.WriteFile(t, st, "later.go", "package x\n")
	commit("unrelated later")
	var out bytes.Buffer
	if err := CmdCovers(&out, []string{"--infer"}); err != nil {
		t.Fatal(err)
	}
	// one older single co-change is weak: the whole-repo sweep suggests it
	// but does not write it.
	if got := st.Get(s.ID()).Field("covers"); len(got) != 0 {
		t.Fatalf("weak evidence must not be auto-written: %v\n%s", got, out.String())
	}
	if !strings.Contains(out.String(), "suggested (not written)") || !strings.Contains(out.String(), "thing.go") {
		t.Fatalf("weak candidate should be suggested:\n%s", out.String())
	}
	// naming the id is confirmation: full inference is written.
	out.Reset()
	if err := CmdCovers(&out, []string{"--infer", s.ID()}); err != nil {
		t.Fatal(err)
	}
	if got := st.Get(s.ID()).Field("covers"); len(got) != 1 || got[0] != "thing.go" {
		t.Fatalf("explicit-id inferred covers: %v\n%s", got, out.String())
	}
	out.Reset()
	CmdCovers(&out, nil)
	if !strings.Contains(out.String(), s.ID()) || !strings.Contains(out.String(), "thing.go") {
		t.Fatalf("covers listing: %s", out.String())
	}
}

func TestInferCandidatesTiers(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "tiers")
	// oldest: strong.go and weak.go once each, weak.go only here
	testutil.WriteFile(t, st, "strong.go", "package x\n")
	testutil.WriteFile(t, st, "weak.go", "package x\n")
	commit("spec + strong + weak")
	// strong again: strong.go's second co-change, and the spec travels along
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "strong.go", "package x // 2\n")
	commit("spec + strong #2")
	// moderate: only in the newest spec-touching commit
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "moderate.go", "package x\n")
	commit("spec + moderate")
	cands := git.LoadFull(st.Root).InferCandidates(*st.Get(s.ID()))
	tierOf := map[string]git.Tier{}
	for _, c := range cands {
		tierOf[c.Path] = c.Tier
	}
	if tierOf["strong.go"] != git.TierStrong || tierOf["moderate.go"] != git.TierModerate || tierOf["weak.go"] != git.TierWeak {
		t.Fatalf("tiers: %+v (candidates %+v)", tierOf, cands)
	}
	for i := 1; i < len(cands); i++ {
		if cands[i-1].Tier > cands[i].Tier {
			t.Fatalf("candidates not ordered strong→weak: %+v", cands)
		}
	}
}

func TestVerifiedClearsDrift(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "v", "app.go")
	testutil.WriteFile(t, st, "app.go", "1")
	commit("init")
	testutil.WriteFile(t, st, "app.go", "2")
	commit("change")
	if driftOf(t, st, s.ID()) == nil {
		t.Fatal("expected drift before verifying")
	}
	if err := CmdVerified(io.Discard, []string{s.ID()}); err != nil {
		t.Fatal(err)
	}
	if v := spec.MetaGet(st.Get(s.ID()).Meta, "verified", ""); len(v) < 7 {
		t.Fatalf("verified not stamped: %q", v)
	}
	commit("verify")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("verified spec should be in sync")
	}
	testutil.WriteFile(t, st, "app.go", "3")
	commit("change again")
	if driftOf(t, st, s.ID()) == nil {
		t.Fatal("drift should return when covered code changes after verifying")
	}
}

func TestDriftCommandOutputAndCheck(t *testing.T) {
	st := repofixture.Setup(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "out", "app.go")
	bare := testutil.LiveFeature(t, st, "nocov")
	testutil.WriteFile(t, st, "app.go", "1")
	commit("init")
	testutil.WriteFile(t, st, "app.go", "2")
	commit("Change the app")
	var out bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	o := out.String()
	for _, want := range []string{s.ID() + "  may be stale — app.go (explicit) changed", "Change the app", "No coverage, can't check (run spec covers --infer): " + bare.ID(), "1 spec(s) may be stale"} {
		if !strings.Contains(o, want) {
			t.Fatalf("drift output missing %q:\n%s", want, o)
		}
	}
	out.Reset()
	if err := cmdcheck.CmdCheck(&out, io.Discard); err != nil {
		t.Fatalf("drift must not fail spec check: %v", err)
	}
	if !strings.Contains(out.String(), "WARN  "+s.ID()+" may be stale: app.go") {
		t.Fatalf("check should warn about drift:\n%s", out.String())
	}
}

func TestDriftWithoutGit(t *testing.T) {
	repofixture.Setup(t)
	var out bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &out, io.Discard, nil); err != nil || !strings.Contains(out.String(), "needs git") {
		t.Fatalf("no-git drift: %v %s", err, out.String())
	}
	out.Reset()
	if err := cmdcheck.CmdCheck(&out, io.Discard); err != nil || strings.Contains(out.String(), "stale") {
		t.Fatalf("check without git should be silent about drift: %v %s", err, out.String())
	}
}

func TestDriftReviewAccurate(t *testing.T) {
	st, s, _ := repofixture.DriftedSpec(t)
	promptFile := testutil.FakeReviewAgent(t, st, "VERDICT: accurate\nREASON: the change doesn't affect this spec\n")
	var out bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ACCURATE — the change doesn't affect this spec") || spec.MetaGet(st.Get(s.ID()).Meta, "verified", "") == "" {
		t.Fatalf("accurate verdict should stamp verified:\n%s", out.String())
	}
	prompt, _ := os.ReadFile(promptFile)
	if !strings.Contains(string(prompt), "NEW behavior") || !strings.Contains(string(prompt), "VERDICT: accurate|stale") {
		t.Fatalf("review prompt should include the diff and format:\n%s", prompt)
	}
}

func TestDriftReviewContinuesPastFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	good := testutil.LiveFeature(t, st, "good", "good.go")
	bad := testutil.LiveFeature(t, st, "bad", "bad.go")
	testutil.WriteFile(t, st, "good.go", "v1\n")
	testutil.WriteFile(t, st, "bad.go", "v1\n")
	commit("init")
	testutil.WriteFile(t, st, "good.go", "v2\n")
	testutil.WriteFile(t, st, "bad.go", "v2\n")
	commit("change both")

	// the fake agent fails on the spec whose id appears in the prompt
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte("VERDICT: accurate\nREASON: fine\n"), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ngrep -q '"+bad.ID()+"' '"+promptFile+"' && exit 1\ncat '"+outFile+"'\n"), 0o755)
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")

	var out, errs bytes.Buffer
	err := CmdDrift(strings.NewReader(""), &out, &errs, []string{"--review"})
	if err == nil || !strings.Contains(err.Error(), bad.ID()) {
		t.Fatalf("expected failure naming %s: %v", bad.ID(), err)
	}
	if !strings.Contains(errs.String(), bad.ID()+": review failed") {
		t.Fatalf("failure not reported:\n%s", errs.String())
	}
	if !strings.Contains(out.String(), good.ID()+": ACCURATE") {
		t.Fatalf("good spec not reviewed:\n%s", out.String())
	}
	if spec.MetaGet(st.Get(good.ID()).Meta, "verified", "") == "" {
		t.Fatal("good spec should be stamped verified despite the failure")
	}
}

func TestDriftReviewStale(t *testing.T) {
	st, s, _ := repofixture.DriftedSpec(t)
	newBody := "# reviewed\n\n## Summary\n\nnow describes NEW behavior\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	testutil.FakeReviewAgent(t, st, "VERDICT: stale\nREASON: behavior changed\n\n"+newBody)
	testutil.SetTerminal(t, false)

	// not interactive, no --yes → shows the diff, doesn't apply
	var out bytes.Buffer
	CmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", s.ID()})
	if !strings.Contains(out.String(), "STALE — behavior changed") || !strings.Contains(out.String(), "+now describes NEW behavior") || !strings.Contains(out.String(), "not applied") {
		t.Fatalf("stale verdict output:\n%s", out.String())
	}
	if strings.Contains(st.Get(s.ID()).Body, "NEW behavior") {
		t.Fatal("must not apply without confirmation")
	}
	// --yes applies and stamps verified
	out.Reset()
	CmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", "--yes"})
	got := st.Get(s.ID())
	if !strings.Contains(got.Body, "now describes NEW behavior") || spec.MetaGet(got.Meta, "verified", "") == "" {
		t.Fatalf("--yes should apply the update:\n%s\n%s", out.String(), got.Body)
	}
	// interactive y also applies
	st2, s2, _ := repofixture.DriftedSpec(t)
	testutil.FakeReviewAgent(t, st2, "VERDICT: stale\nREASON: r\n\n"+newBody)
	testutil.SetTerminal(t, true)
	out.Reset()
	CmdDrift(strings.NewReader("y\n"), &out, io.Discard, []string{"--review"})
	if !strings.Contains(st2.Get(s2.ID()).Body, "NEW behavior") {
		t.Fatalf("answering y should apply:\n%s", out.String())
	}
}

func TestDriftReviewAutoApplyConfig(t *testing.T) {
	st, s, _ := repofixture.DriftedSpec(t)
	newBody := "# reviewed\n\n## Summary\n\nnow describes NEW behavior\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	testutil.FakeReviewAgent(t, st, "VERDICT: stale\nREASON: behavior changed\n\n"+newBody)
	configPath := filepath.Join(st.Root, repo.ConfigDir, "config.yml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, ".spec/config.yml", string(raw)+"drift_review: auto\n")
	testutil.SetTerminal(t, false)

	var out bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", s.ID()}); err != nil {
		t.Fatal(err)
	}
	got := st.Get(s.ID())
	if !strings.Contains(got.Body, "now describes NEW behavior") || spec.MetaGet(got.Meta, "verified", "") == "" {
		t.Fatalf("configured auto-apply should update and stamp the spec:\n%s\n%s", out.String(), got.Body)
	}
}

func TestDriftReviewNoAutoApplyOverridesConfig(t *testing.T) {
	st, s, _ := repofixture.DriftedSpec(t)
	newBody := "# reviewed\n\n## Summary\n\nnow describes NEW behavior\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	testutil.FakeReviewAgent(t, st, "VERDICT: stale\nREASON: behavior changed\n\n"+newBody)
	configPath := filepath.Join(st.Root, repo.ConfigDir, "config.yml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, ".spec/config.yml", string(raw)+"drift_review: auto\n")
	testutil.SetTerminal(t, false)

	var out bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", "--no-auto-apply", s.ID()}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(st.Get(s.ID()).Body, "now describes NEW behavior") {
		t.Fatalf("--no-auto-apply should restore confirmation:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "not applied") || strings.Contains(out.String(), "set drift_review") {
		t.Fatalf("expected the unapplied proposal output without redundant config advice:\n%s", out.String())
	}
}

func TestDriftReviewAutoApplyConfigPrecedence(t *testing.T) {
	for _, global := range []string{"ask", "auto", "none"} {
		for _, repo := range []string{"", "ask", "auto", "none"} {
			t.Run(global+"/"+repo, func(t *testing.T) {
				st := testutil.SetupFiles(t)
				if err := os.MkdirAll(filepath.Dir(config.GlobalConfigPath()), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(config.GlobalConfigPath(), []byte("drift_review: "+global+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				want := global
				if repo != "" {
					testutil.WriteFile(t, st, ".spec/config.yml", "drift_review: "+repo+"\n")
					want = repo
				}
				cfg := config.LoadConfig(st.Root)
				if cfg.DriftReview != want || cfg.ConfigError() != nil {
					t.Fatalf("want %s, got %s: %v", want, cfg.DriftReview, cfg.ConfigError())
				}
				if !strings.Contains(cfg.String(), "drift_review: "+want) {
					t.Fatal("effective config missing policy")
				}
			})
		}
	}
}

func TestDriftReviewYesAndNoAutoApplyConflict(t *testing.T) {
	if err := CmdDrift(strings.NewReader(""), io.Discard, io.Discard, []string{"--review", "--yes", "--no-auto-apply"}); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("expected mutually exclusive flags error, got %v", err)
	}
}

func TestSpecPatchChanges(t *testing.T) {
	patch := `diff --git a/specs/features/F.md b/specs/features/F.md
--- a/specs/features/F.md
+++ b/specs/features/F.md
@@ -1,3 +1,4 @@
 ---
+covers: [app.go]
 id: F
diff --git a/specs/features/G.md b/specs/features/G.md
--- a/specs/features/G.md
+++ b/specs/features/G.md
@@ -5,1 +5,1 @@
-old text
+new text
diff --git a/specs/features/H.md b/specs/features/H.md
new file mode 100644
--- /dev/null
+++ b/specs/features/H.md
@@ -0,0 +1 @@
+# H
`
	got := git.SpecPatchChanges(patch)
	if got["specs/features/F.md"] || !got["specs/features/G.md"] || !got["specs/features/H.md"] {
		t.Fatalf("covers-only F should be false, G and H true: %v", got)
	}
}

func TestDriftReviewPolicyModes(t *testing.T) {
	for _, mode := range []string{"ask", "auto", "none"} {
		for _, yes := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/yes=%t", mode, yes), func(t *testing.T) {
				st, spec, _ := repofixture.DriftedSpec(t)
				testutil.FakeReviewAgent(t, st, "VERDICT: stale\nREASON: changed\n\n# reviewed\n\n## Summary\n\nnew policy body\n")
				raw, err := os.ReadFile(config.RepoConfigPath(st.Root))
				if err != nil {
					t.Fatal(err)
				}
				testutil.WriteFile(t, st, ".spec/config.yml", string(raw)+"drift_review: "+mode+"\n")
				testutil.SetTerminal(t, false)
				args := []string{"--review"}
				if yes {
					args = append(args, "--yes")
				}
				var out bytes.Buffer
				if err := CmdDrift(strings.NewReader(""), &out, io.Discard, args); err != nil {
					t.Fatal(err)
				}
				applied := strings.Contains(st.Get(spec.ID()).Body, "new policy body")
				if applied != (mode == "auto" || yes) {
					t.Fatalf("wrong application for %s, yes=%t: %s", mode, yes, out.String())
				}
				if !strings.Contains(out.String(), "STALE") {
					t.Fatal("explicit review must run even under none")
				}
			})
		}
	}
}

func TestDriftReviewInvalidPolicy(t *testing.T) {
	for _, value := range []string{"yes", "true", "bogus", ""} {
		t.Run(value, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			testutil.WriteFile(t, st, ".spec/config.yml", "drift_review: "+value+"\nagent_cmd: nonexistent-review-agent\n")
			err := CmdDrift(strings.NewReader(""), io.Discard, io.Discard, []string{"--review"})
			if err == nil || !strings.Contains(err.Error(), "want ask, auto, or none") {
				t.Fatalf("expected policy diagnostic, got %v", err)
			}
		})
	}
}

func TestDriftProvenanceExplicitAndInferred(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	// inferred.go travels with the spec repeatedly but is never covered.
	s := testutil.LiveFeature(t, st, "prov", "app.go")
	testutil.WriteFile(t, st, "app.go", "package app\n")
	testutil.WriteFile(t, st, "inferred.go", "package app\n")
	commit("spec + code")
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "inferred.go", "package app // 2\n")
	commit("spec + code again")
	// newer code changes: app.go (explicit) and inferred.go (strong, uncovered)
	testutil.WriteFile(t, st, "app.go", "package app // 3\n")
	testutil.WriteFile(t, st, "inferred.go", "package app // 3\n")
	commit("change both")
	d := git.LoadDrift(st.Root).Drift(*st.Get(s.ID()))
	if d == nil || !git.ContainsStr(d.Files, "app.go") {
		t.Fatalf("explicit change not flagged: %+v", d)
	}
	if git.ContainsStr(d.Files, "inferred.go") {
		t.Fatalf("uncovered file must not drive staleness: %v", d.Files)
	}
	if !git.ContainsStr(d.InferredFiles, "inferred.go") {
		t.Fatalf("strong inferred-but-uncovered change missing: %v", d.InferredFiles)
	}
	var out bytes.Buffer
	printDrift(&out, d)
	if !strings.Contains(out.String(), "app.go (explicit)") || !strings.Contains(out.String(), "inferred.go (inferred)") {
		t.Fatalf("provenance labels missing:\n%s", out.String())
	}
}

func TestCoversInferWritesOnlyStrong(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "bulk")
	// strong.go travels with the spec twice
	testutil.WriteFile(t, st, "strong.go", "package x\n")
	commit("spec + strong #1")
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "strong.go", "package x // 2\n")
	commit("spec + strong #2")
	// moderate.go only in the newest spec-touching commit
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "moderate.go", "package x\n")
	commit("spec + moderate")
	var out bytes.Buffer
	if err := CmdCovers(&out, []string{"--infer"}); err != nil {
		t.Fatal(err)
	}
	got := st.Get(s.ID()).Field("covers")
	if len(got) != 1 || got[0] != "strong.go" {
		t.Fatalf("bare --infer should write strong only, got %v\n%s", got, out.String())
	}
	if !strings.Contains(out.String(), "moderate.go (moderate") {
		t.Fatalf("moderate candidate should be suggested:\n%s", out.String())
	}
}

func TestDriftReportsInferredGapNotStale(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	// covering.go is explicitly covered; inferred.go travels with the spec
	// but is never covered.
	s := testutil.LiveFeature(t, st, "gap", "covering.go")
	testutil.WriteFile(t, st, "covering.go", "package x\n")
	testutil.WriteFile(t, st, "inferred.go", "package x\n")
	commit("spec + code")
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "inferred.go", "package x // 2\n")
	commit("spec + inferred #2")
	// Only inferred.go changes; the explicit file stays put.
	testutil.WriteFile(t, st, "inferred.go", "package x // 3\n")
	commit("inferred again")
	stale, gaps, uncovered := git.LoadDrift(st.Root).SystemDrift(st, config.LoadConfig(st.Root))
	if len(uncovered) != 0 {
		t.Fatalf("unexpected uncovered: %v", uncovered)
	}
	if len(stale) != 0 {
		t.Fatalf("inferred-only gap must not count as stale: %+v", stale[0])
	}
	if len(gaps) != 1 || gaps[0].Spec.ID() != s.ID() || !git.ContainsStr(gaps[0].InferredFiles, "inferred.go") {
		t.Fatalf("expected one inferred gap for %s, got %+v", s.ID(), gaps)
	}
	var out bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "coverage gap") || !strings.Contains(out.String(), "advisory, not drift") {
		t.Fatalf("human output should show gap without drift:\n%s", out.String())
	}
}

func TestDriftJSONCoverageGaps(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "jg", "covering.go")
	testutil.WriteFile(t, st, "covering.go", "package x\n")
	testutil.WriteFile(t, st, "inferred.go", "package x\n")
	commit("spec + code")
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "inferred.go", "package x // 2\n")
	commit("spec + inferred #2")
	testutil.WriteFile(t, st, "inferred.go", "package x // 3\n")
	commit("inferred again")
	var buf bytes.Buffer
	if err := CmdDrift(strings.NewReader(""), &buf, io.Discard, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res driftJSON
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if len(res.Specs) != 0 {
		t.Fatalf("inferred gap must not appear in specs: %+v", res.Specs)
	}
	if len(res.CoverageGaps) != 1 || !git.ContainsStr(res.CoverageGaps[0].InferredFiles, "inferred.go") {
		t.Fatalf("coverage_gaps: %+v", res.CoverageGaps)
	}
}

// TestDriftLoadIsScoped guards FEAT-110: drift must not walk whole-repo
// history. A commit that touches neither specs/ nor covered code is never
// selected, yet inference still sees an uncovered file co-changed with the
// spec (because --full-diff expands the commits that *are* selected).
func TestDriftLoadIsScoped(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "scope", "app.go")
	testutil.WriteFile(t, st, "app.go", "package app\n")
	commit("spec + app")
	// A no-spec commit touching only unrelated code must not be selected; a
	// whole-repo walk would include it.
	testutil.WriteFile(t, st, "unrelated.go", "package x\n")
	commit("unrelated churn, no spec")
	g := git.LoadDrift(st.Root)
	for _, c := range g.Commits {
		if git.ContainsStr(c.Files, "unrelated.go") {
			t.Fatalf("scoped loader selected a commit that touches no spec or covered path: %v", c.Files)
		}
	}
	// An uncovered file landed in a spec-touching commit is still inferred.
	testutil.EditSpecBody(t, st, s)
	testutil.WriteFile(t, st, "cochanged.go", "package x\n")
	commit("spec + uncovered code")
	got := git.LoadDrift(st.Root).InferCovers(*st.Get(s.ID()))
	if !git.ContainsStr(got, "cochanged.go") {
		t.Fatalf("scoped inference dropped an uncovered co-changed file: %v", got)
	}
}
