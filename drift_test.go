package main

import (
	"bytes"
	"fmt"
	testutil "github.com/blindly/spec/internal/testutil"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// gitInit makes st.Root a git repo and returns a commit function that
// commits everything with a distinct, fixed date per commit.
func gitInit(t *testing.T, st Store) func(msg string) {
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

func writeFile(t *testing.T, st Store, rel, content string) { testutil.WriteFile(t, st, rel, content) }

func liveFeature(t *testing.T, st Store, title string, covers ...string) Spec {
	t.Helper()
	extra := map[string][]string{"status": {"implemented"}}
	if len(covers) > 0 {
		extra["covers"] = covers
	}
	s, err := st.Create("feature", title, "# "+title+"\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n", extra)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// editSpecBody preserves frontmatter and appends a line, so a commit changes
// the spec's content (unlike a covers-only edit).
func editSpecBody(t *testing.T, st Store, s Spec) {
	t.Helper()
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, st, relPath(st, s.Path), string(raw)+"\nedited\n")
}

func driftOf(t *testing.T, st Store, id string) *driftInfo {
	t.Helper()
	g := loadGit(st.Root)
	if g == nil {
		t.Fatal("not a git repo")
	}
	return g.Drift(*st.Get(id))
}

func TestDriftIgnoresSharedPlumbingFiles(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	// hub.go is covered by 5 specs — shared plumbing, not a staleness signal
	a := liveFeature(t, st, "A", "hub.go", "a.go")
	for _, title := range []string{"B", "C", "D", "E"} {
		liveFeature(t, st, title, "hub.go")
	}
	writeFile(t, st, "hub.go", "v1\n")
	writeFile(t, st, "a.go", "v1\n")
	commit("specs and code")
	writeFile(t, st, "hub.go", "v2\n")
	commit("change shared file")
	if d := driftOf(t, st, a.ID()); d != nil {
		t.Fatalf("shared-file change flagged %s: %v", a.ID(), d.Files)
	}
	// a change to a spec-specific file still flags — and the shared file
	// isn't listed among the changes
	writeFile(t, st, "a.go", "v2\n")
	commit("change specific file")
	d := driftOf(t, st, a.ID())
	if d == nil || !containsStr(d.Files, "a.go") {
		t.Fatalf("specific change not flagged: %+v", d)
	}
	if containsStr(d.Files, "hub.go") {
		t.Fatalf("shared file reported as changed: %v", d.Files)
	}

	// inferCovers won't add a shared file to a new spec's covers
	f := liveFeature(t, st, "fresh")
	writeFile(t, st, "hub.go", "v3\n")
	writeFile(t, st, "other.go", "v1\n")
	commit("fresh spec + shared churn")
	got := loadGitFull(st.Root).InferCovers(*st.Get(f.ID()))
	if containsStr(got, "hub.go") || !containsStr(got, "other.go") {
		t.Fatalf("inferCovers: %v", got)
	}

	// post-apply coverage tracking skips shared files too
	var buf bytes.Buffer
	trackCoverage(&buf, st, loadConfig(st.Root), f.ID(), []string{"hub.go", "z.go"}, true)
	got = st.Get(f.ID()).Field("covers")
	if containsStr(got, "hub.go") || !containsStr(got, "z.go") {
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
		if got := coverMatches(c.pattern, c.file); got != c.want {
			t.Fatalf("%q vs %q: got %v", c.pattern, c.file, got)
		}
	}
}

func TestIsCodeFile(t *testing.T) {
	yes := []string{"web.go", "cmd/main.go", "src/app.ts", "lib/util.py", "go.mod"}
	no := []string{"README.md", "specs/features/FEAT-001-x.md", ".spec/config.yml", ".github/workflows/ci.yml",
		"web_test.go", "src/app.test.ts", "src/app.spec.js", "tests/test_x.py", "test_util.py", "VERSION", "go.sum", "notes.txt"}
	for _, f := range yes {
		if !isCodeFile(f) {
			t.Fatalf("%s should be code", f)
		}
	}
	for _, f := range no {
		if isCodeFile(f) {
			t.Fatalf("%s should not be code", f)
		}
	}
}

func TestDriftDetection(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "board", "app.go", "lib/")
	writeFile(t, st, "app.go", "package app\n")
	writeFile(t, st, "lib/x.go", "package lib\n")
	commit("implement board")
	if d := driftOf(t, st, s.ID()); d != nil {
		t.Fatalf("spec committed with its code should be in sync: %+v", d)
	}

	// covered file changes later, without the spec → flagged
	writeFile(t, st, "app.go", "package app\n// changed\n")
	commit("change app")
	d := driftOf(t, st, s.ID())
	if d == nil || strings.Join(d.Files, ",") != "app.go" || len(d.Commits) != 1 || d.Commits[0].Subject != "change app" {
		t.Fatalf("expected drift on app.go from 'change app': %+v", d)
	}

	// spec updated in a later commit → in sync again
	os.WriteFile(st.Get(s.ID()).Path, []byte(dumpFrontmatter(s.Meta, s.Body+"\nupdated.\n")), 0o644)
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("a spec with uncommitted edits counts as being updated")
	}
	commit("update spec")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("spec updated after the code change should be in sync")
	}

	// uncommitted change in a covered directory → flagged as uncommitted
	writeFile(t, st, "lib/y.go", "package lib\n")
	if d := driftOf(t, st, s.ID()); d == nil || len(d.Uncommitted) != 1 || d.Uncommitted[0] != "lib/y.go" {
		t.Fatalf("uncommitted covered change should flag: %+v", d)
	}
	// spec and code changed in the same commit → in sync
	os.WriteFile(st.Get(s.ID()).Path, []byte(dumpFrontmatter(s.Meta, s.Body+"\nupdated again.\n")), 0o644)
	commit("code and spec together")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("same-commit spec update should be in sync")
	}
	// unrelated file → not flagged
	writeFile(t, st, "other.go", "package other\n")
	commit("unrelated")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("uncovered file shouldn't flag")
	}
}

// Adding or changing covers: is bookkeeping, not an update to what the spec
// says — it must not hide drift (found dogfooding on this repo).
func TestCoversChangeDoesNotCountAsUpdate(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "c")
	writeFile(t, st, "app.go", "1")
	commit("init")
	writeFile(t, st, "app.go", "2")
	commit("change app")
	if err := cmdCovers(io.Discard, []string{"--infer", s.ID()}); err != nil {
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
	st := setupRepo(t)
	commit := gitInit(t, st)
	covered := liveFeature(t, st, "covered spec")
	coverer := liveFeature(t, st, "covering spec", relPath(st, covered.Path))
	commit("init")

	bumpVerified := func() {
		t.Helper()
		sp := st.Get(covered.ID())
		sp.Meta["verified"] = []string{"0000000000000000000000000000000000000001"}
		if err := writeFileAtomic(sp.Path, []byte(dumpFrontmatter(sp.Meta, sp.Body)), 0o644); err != nil {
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
	if err := writeFileAtomic(sp.Path, []byte(dumpFrontmatter(sp.Meta, sp.Body)), 0o644); err != nil {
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

	editSpecBody(t, st, covered)
	commit("prose change on covered spec")
	d := driftOf(t, st, coverer.ID())
	if d == nil || len(d.Files) != 1 || d.Files[0] != relPath(st, covered.Path) {
		t.Fatalf("prose change to covered spec should flag: %+v", d)
	}
}

func TestSystemDriftScope(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	live := liveFeature(t, st, "live", "app.go")
	wip, _ := st.Create("feature", "wip", "# wip\n", map[string][]string{"status": {"accepted"}, "covers": {"app.go"}})
	bare := liveFeature(t, st, "bare")
	writeFile(t, st, "app.go", "package app\n")
	commit("init")
	writeFile(t, st, "app.go", "package app\n// v2\n")
	commit("v2")
	stale, _, uncovered := loadGit(st.Root).SystemDrift(st, loadConfig(st.Root))
	if len(stale) != 1 || stale[0].Spec.ID() != live.ID() {
		t.Fatalf("only the system spec should be checked, got %d stale", len(stale))
	}
	if len(uncovered) != 1 || uncovered[0] != bare.ID() {
		t.Fatalf("uncovered: %v", uncovered)
	}
	_ = wip
}

func TestCoversInfer(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "thing")
	writeFile(t, st, "thing.go", "package x\n")
	writeFile(t, st, "thing_test.go", "package x\n")
	writeFile(t, st, "README.md", "# r\n")
	commit("implement thing")
	// a newer spec-only change makes the thing.go co-change older → weak
	editSpecBody(t, st, s)
	commit("refine spec")
	writeFile(t, st, "later.go", "package x\n")
	commit("unrelated later")
	var out bytes.Buffer
	if err := cmdCovers(&out, []string{"--infer"}); err != nil {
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
	if err := cmdCovers(&out, []string{"--infer", s.ID()}); err != nil {
		t.Fatal(err)
	}
	if got := st.Get(s.ID()).Field("covers"); len(got) != 1 || got[0] != "thing.go" {
		t.Fatalf("explicit-id inferred covers: %v\n%s", got, out.String())
	}
	out.Reset()
	cmdCovers(&out, nil)
	if !strings.Contains(out.String(), s.ID()) || !strings.Contains(out.String(), "thing.go") {
		t.Fatalf("covers listing: %s", out.String())
	}
}

func TestInferCandidatesTiers(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "tiers")
	// oldest: strong.go and weak.go once each, weak.go only here
	writeFile(t, st, "strong.go", "package x\n")
	writeFile(t, st, "weak.go", "package x\n")
	commit("spec + strong + weak")
	// strong again: strong.go's second co-change, and the spec travels along
	editSpecBody(t, st, s)
	writeFile(t, st, "strong.go", "package x // 2\n")
	commit("spec + strong #2")
	// moderate: only in the newest spec-touching commit
	editSpecBody(t, st, s)
	writeFile(t, st, "moderate.go", "package x\n")
	commit("spec + moderate")
	cands := loadGitFull(st.Root).InferCandidates(*st.Get(s.ID()))
	tierOf := map[string]coverageTier{}
	for _, c := range cands {
		tierOf[c.Path] = c.Tier
	}
	if tierOf["strong.go"] != tierStrong || tierOf["moderate.go"] != tierModerate || tierOf["weak.go"] != tierWeak {
		t.Fatalf("tiers: %+v (candidates %+v)", tierOf, cands)
	}
	for i := 1; i < len(cands); i++ {
		if cands[i-1].Tier > cands[i].Tier {
			t.Fatalf("candidates not ordered strong→weak: %+v", cands)
		}
	}
}

func TestVerifiedClearsDrift(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "v", "app.go")
	writeFile(t, st, "app.go", "1")
	commit("init")
	writeFile(t, st, "app.go", "2")
	commit("change")
	if driftOf(t, st, s.ID()) == nil {
		t.Fatal("expected drift before verifying")
	}
	if err := cmdVerified(io.Discard, []string{s.ID()}); err != nil {
		t.Fatal(err)
	}
	if v := metaGet(st.Get(s.ID()).Meta, "verified", ""); len(v) < 7 {
		t.Fatalf("verified not stamped: %q", v)
	}
	commit("verify")
	if driftOf(t, st, s.ID()) != nil {
		t.Fatal("verified spec should be in sync")
	}
	writeFile(t, st, "app.go", "3")
	commit("change again")
	if driftOf(t, st, s.ID()) == nil {
		t.Fatal("drift should return when covered code changes after verifying")
	}
}

func TestDriftCommandOutputAndCheck(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "out", "app.go")
	bare := liveFeature(t, st, "nocov")
	writeFile(t, st, "app.go", "1")
	commit("init")
	writeFile(t, st, "app.go", "2")
	commit("Change the app")
	var out bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	o := out.String()
	for _, want := range []string{s.ID() + "  may be stale — app.go (explicit) changed", "Change the app", "No coverage, can't check (run spec covers --infer): " + bare.ID(), "1 spec(s) may be stale"} {
		if !strings.Contains(o, want) {
			t.Fatalf("drift output missing %q:\n%s", want, o)
		}
	}
	out.Reset()
	if err := cmdCheck(&out, io.Discard); err != nil {
		t.Fatalf("drift must not fail spec check: %v", err)
	}
	if !strings.Contains(out.String(), "WARN  "+s.ID()+" may be stale: app.go") {
		t.Fatalf("check should warn about drift:\n%s", out.String())
	}
}

func TestDriftWithoutGit(t *testing.T) {
	setupRepo(t)
	var out bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &out, io.Discard, nil); err != nil || !strings.Contains(out.String(), "needs git") {
		t.Fatalf("no-git drift: %v %s", err, out.String())
	}
	out.Reset()
	if err := cmdCheck(&out, io.Discard); err != nil || strings.Contains(out.String(), "stale") {
		t.Fatalf("check without git should be silent about drift: %v %s", err, out.String())
	}
}

// fakeReviewAgent replies with output and saves the prompt it received.
func fakeReviewAgent(t *testing.T, st Store, output string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir() // outside the repo so it isn't seen as a change
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte(output), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	return promptFile
}

func driftedSpec(t *testing.T) (Store, Spec, func(string)) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "reviewed", "app.go")
	writeFile(t, st, "app.go", "package app // old behavior\n")
	commit("init")
	writeFile(t, st, "app.go", "package app // NEW behavior\n")
	commit("change behavior")
	return st, s, commit
}

func TestDriftReviewAccurate(t *testing.T) {
	st, s, _ := driftedSpec(t)
	promptFile := fakeReviewAgent(t, st, "VERDICT: accurate\nREASON: the change doesn't affect this spec\n")
	var out bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ACCURATE — the change doesn't affect this spec") || metaGet(st.Get(s.ID()).Meta, "verified", "") == "" {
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
	st := setupRepo(t)
	commit := gitInit(t, st)
	good := liveFeature(t, st, "good", "good.go")
	bad := liveFeature(t, st, "bad", "bad.go")
	writeFile(t, st, "good.go", "v1\n")
	writeFile(t, st, "bad.go", "v1\n")
	commit("init")
	writeFile(t, st, "good.go", "v2\n")
	writeFile(t, st, "bad.go", "v2\n")
	commit("change both")

	// the fake agent fails on the spec whose id appears in the prompt
	dir := t.TempDir()
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte("VERDICT: accurate\nREASON: fine\n"), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ngrep -q '"+bad.ID()+"' '"+promptFile+"' && exit 1\ncat '"+outFile+"'\n"), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")

	var out, errs bytes.Buffer
	err := cmdDrift(strings.NewReader(""), &out, &errs, []string{"--review"})
	if err == nil || !strings.Contains(err.Error(), bad.ID()) {
		t.Fatalf("expected failure naming %s: %v", bad.ID(), err)
	}
	if !strings.Contains(errs.String(), bad.ID()+": review failed") {
		t.Fatalf("failure not reported:\n%s", errs.String())
	}
	if !strings.Contains(out.String(), good.ID()+": ACCURATE") {
		t.Fatalf("good spec not reviewed:\n%s", out.String())
	}
	if metaGet(st.Get(good.ID()).Meta, "verified", "") == "" {
		t.Fatal("good spec should be stamped verified despite the failure")
	}
}

func TestDriftReviewStale(t *testing.T) {
	st, s, _ := driftedSpec(t)
	newBody := "# reviewed\n\n## Summary\n\nnow describes NEW behavior\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	fakeReviewAgent(t, st, "VERDICT: stale\nREASON: behavior changed\n\n"+newBody)
	setTerminal(t, false)

	// not interactive, no --yes → shows the diff, doesn't apply
	var out bytes.Buffer
	cmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", s.ID()})
	if !strings.Contains(out.String(), "STALE — behavior changed") || !strings.Contains(out.String(), "+now describes NEW behavior") || !strings.Contains(out.String(), "not applied") {
		t.Fatalf("stale verdict output:\n%s", out.String())
	}
	if strings.Contains(st.Get(s.ID()).Body, "NEW behavior") {
		t.Fatal("must not apply without confirmation")
	}
	// --yes applies and stamps verified
	out.Reset()
	cmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", "--yes"})
	got := st.Get(s.ID())
	if !strings.Contains(got.Body, "now describes NEW behavior") || metaGet(got.Meta, "verified", "") == "" {
		t.Fatalf("--yes should apply the update:\n%s\n%s", out.String(), got.Body)
	}
	// interactive y also applies
	st2, s2, _ := driftedSpec(t)
	fakeReviewAgent(t, st2, "VERDICT: stale\nREASON: r\n\n"+newBody)
	setTerminal(t, true)
	out.Reset()
	cmdDrift(strings.NewReader("y\n"), &out, io.Discard, []string{"--review"})
	if !strings.Contains(st2.Get(s2.ID()).Body, "NEW behavior") {
		t.Fatalf("answering y should apply:\n%s", out.String())
	}
}

func TestDriftReviewAutoApplyConfig(t *testing.T) {
	st, s, _ := driftedSpec(t)
	newBody := "# reviewed\n\n## Summary\n\nnow describes NEW behavior\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	fakeReviewAgent(t, st, "VERDICT: stale\nREASON: behavior changed\n\n"+newBody)
	configPath := filepath.Join(st.Root, configDir, "config.yml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, st, ".spec/config.yml", string(raw)+"drift_review: auto\n")
	setTerminal(t, false)

	var out bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", s.ID()}); err != nil {
		t.Fatal(err)
	}
	got := st.Get(s.ID())
	if !strings.Contains(got.Body, "now describes NEW behavior") || metaGet(got.Meta, "verified", "") == "" {
		t.Fatalf("configured auto-apply should update and stamp the spec:\n%s\n%s", out.String(), got.Body)
	}
}

func TestDriftReviewNoAutoApplyOverridesConfig(t *testing.T) {
	st, s, _ := driftedSpec(t)
	newBody := "# reviewed\n\n## Summary\n\nnow describes NEW behavior\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
	fakeReviewAgent(t, st, "VERDICT: stale\nREASON: behavior changed\n\n"+newBody)
	configPath := filepath.Join(st.Root, configDir, "config.yml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, st, ".spec/config.yml", string(raw)+"drift_review: auto\n")
	setTerminal(t, false)

	var out bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &out, io.Discard, []string{"--review", "--no-auto-apply", s.ID()}); err != nil {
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
				st := setupRepo(t)
				if err := os.MkdirAll(filepath.Dir(globalConfigPath()), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(globalConfigPath(), []byte("drift_review: "+global+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				want := global
				if repo != "" {
					writeFile(t, st, ".spec/config.yml", "drift_review: "+repo+"\n")
					want = repo
				}
				cfg := loadConfig(st.Root)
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

func TestApplyDriftReviewAutoApplyConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	for _, mode := range []string{"ask", "auto", "none"} {
		for _, opts := range []applyOpts{{}, {Yes: true}, {NoReview: true, Yes: true}} {
			t.Run(fmt.Sprintf("%s/%+v", mode, opts), func(t *testing.T) {
				st := setupRepo(t)
				commit := gitInit(t, st)
				other := liveFeature(t, st, "other", "shared.go")
				target := featureWithStatus(t, st, "target", "accepted")
				writeFile(t, st, "shared.go", "package x\n")
				newBody := "# other\n\n## Summary\n\nupdated by drift review\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
				fake := filepath.Join(st.Root, "fakeagent.sh")
				script := `#!/bin/sh
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q 'You are checking whether a spec still describes'; then
printf 'VERDICT: stale\nREASON: behavior changed\n\n'
cat <<'REVIEWBODY'
` + newBody + `REVIEWBODY
exit 0
fi
printf '// edited\n' >> shared.go
for f in specs/*/` + target + `-*.md; do
  sed 's/^status: .*/status: implemented/' "$f" > "$f.t" && mv "$f.t" "$f"
done
echo applied
`
				os.WriteFile(fake, []byte(script), 0o755)
				writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\ndrift_review: "+mode+"\n")
				commit("init")
				setTerminal(t, false)
				if _, err := runApply(nil, applyOpts{}, ""); err == nil || !strings.Contains(err.Error(), "--yes") {
					t.Fatalf("drift auto-apply must not bypass bare apply confirmation: %v", err)
				}

				out, err := runApply([]string{target}, opts, "")
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				got := st.Get(other.ID())
				wantApply := mode != "none" && !opts.NoReview && (mode == "auto" || opts.Yes)
				if strings.Contains(got.Body, "updated by drift review") != wantApply || (metaGet(got.Meta, "verified", "") != "") != wantApply {
					t.Fatalf("post-apply drift review should auto-apply and stamp %s:\n%s\n%s", other.ID(), out, got.Body)
				}
				if (mode == "none" || opts.NoReview) && strings.Contains(out, "against") {
					t.Fatal("disabled review launched agent")
				}
			})
		}
	}
}

func TestDriftReviewYesAndNoAutoApplyConflict(t *testing.T) {
	if err := cmdDrift(strings.NewReader(""), io.Discard, io.Discard, []string{"--review", "--yes", "--no-auto-apply"}); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("expected mutually exclusive flags error, got %v", err)
	}
}

func TestDriftReviewAutoApplyDocs(t *testing.T) {
	for _, want := range []string{"drift_review", "--no-auto-apply"} {
		if !strings.Contains(commandDocByName["drift"], want) {
			t.Fatalf("drift help missing %q", want)
		}
		if !strings.Contains(globalConfigTemplate, "drift_review") || !strings.Contains(repoConfigTemplate, "drift_review") {
			t.Fatal("config templates missing drift_review")
		}
	}
	if !containsStr(completionTable["drift"].flags, "--no-auto-apply") {
		t.Fatal("drift completion missing --no-auto-apply")
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "drift_review") {
		t.Fatal("README missing drift_review")
	}
}

func TestApplyTracksCoverage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := setupRepo(t)
	commit := gitInit(t, st)
	other := liveFeature(t, st, "other", "shared.go")
	target := featureWithStatus(t, st, "target", "accepted")
	writeFile(t, st, "shared.go", "package x\n")
	// the fake agent edits shared.go and new.go, then marks the target implemented
	dir := t.TempDir()
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte(`#!/bin/sh
cat > /dev/null
echo "// edited" >> shared.go
echo "package x" > new.go
for f in specs/features/`+target+`-*.md; do sed 's/^status: .*/status: implemented/' "$f" > "$f.t" && mv "$f.t" "$f"; done
`), 0o755)
	writeFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	commit("init")

	out, err := runApply([]string{target}, applyOpts{}, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	covers := strings.Join(st.Get(target).Field("covers"), ",")
	if !strings.Contains(covers, "shared.go") || !strings.Contains(covers, "new.go") || strings.Contains(covers, "specs/") {
		t.Fatalf("applied spec should cover the code files the agent changed, got %q\n%s", covers, out)
	}
	if !strings.Contains(out, "Other specs cover files this run changed") || !strings.Contains(out, other.ID()+" (shared.go)") {
		t.Fatalf("should warn about other specs covering changed files:\n%s", out)
	}
}

func TestApplyPromptListsStaleSpecs(t *testing.T) {
	st, s, _ := driftedSpec(t)
	featureWithStatus(t, st, "next", "accepted")
	var buf bytes.Buffer
	if err := cmdApply(strings.NewReader(""), &buf, io.Discard, []string{"FEAT-002"}, applyOpts{Print: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "may already be out of date") || !strings.Contains(buf.String(), s.ID()+" (app.go)") {
		t.Fatalf("apply prompt should list possibly-stale specs:\n%s", buf.String())
	}
}

// newTestServer serves st's web UI and returns its base URL.
func newTestServer(t *testing.T, st Store) string {
	t.Helper()
	srv := httptest.NewServer(testWebHandler(st, loadConfig(st.Root), "t"))
	t.Cleanup(srv.Close)
	return srv.URL
}

// The web server caches git state between requests; it must still notice
// new commits and uncommitted edits.
func TestWebGitCacheInvalidates(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "cached", "app.go")
	writeFile(t, st, "app.go", "1")
	commit("init")
	srv := newTestServer(t, st)
	badge := `may be stale</span>`
	if strings.Contains(webGet(t, srv+"/system"), badge) {
		t.Fatal("no drift yet")
	}
	writeFile(t, st, "app.go", "2") // uncommitted change to a covered file
	if !strings.Contains(webGet(t, srv+"/system"), badge) {
		t.Fatal("cache didn't notice an uncommitted edit")
	}
	os.WriteFile(st.Get(s.ID()).Path, []byte(dumpFrontmatter(s.Meta, s.Body+"\nupdated\n")), 0o644)
	commit("update spec and code")
	if strings.Contains(webGet(t, srv+"/system"), badge) {
		t.Fatal("cache didn't notice a new commit")
	}
	writeFile(t, st, "app.go", "3")
	commit("code only")
	if !strings.Contains(webGet(t, srv+"/system"), badge) {
		t.Fatal("cache didn't notice a commit touching covered code")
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
	got := specPatchChanges(patch)
	if got["specs/features/F.md"] || !got["specs/features/G.md"] || !got["specs/features/H.md"] {
		t.Fatalf("covers-only F should be false, G and H true: %v", got)
	}
}

func TestWebDriftBadge(t *testing.T) {
	st, s, _ := driftedSpec(t)
	srv := newTestServer(t, st)
	sys := webGet(t, srv+"/system")
	if !strings.Contains(sys, `<span class="badge stale" title="changed since last updated: app.go">may be stale</span>`) {
		t.Fatalf("system view badge missing:\n%s", sys)
	}
	page := webGet(t, srv+"/spec/"+s.ID())
	if !strings.Contains(page, "change behavior") || !strings.Contains(page, "spec verified "+s.ID()) {
		t.Fatalf("spec page drift note missing:\n%s", page)
	}
}

func TestDriftReviewPolicyModes(t *testing.T) {
	for _, mode := range []string{"ask", "auto", "none"} {
		for _, yes := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/yes=%t", mode, yes), func(t *testing.T) {
				st, spec, _ := driftedSpec(t)
				fakeReviewAgent(t, st, "VERDICT: stale\nREASON: changed\n\n# reviewed\n\n## Summary\n\nnew policy body\n")
				raw, err := os.ReadFile(repoConfigPath(st.Root))
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, st, ".spec/config.yml", string(raw)+"drift_review: "+mode+"\n")
				setTerminal(t, false)
				args := []string{"--review"}
				if yes {
					args = append(args, "--yes")
				}
				var out bytes.Buffer
				if err := cmdDrift(strings.NewReader(""), &out, io.Discard, args); err != nil {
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
			st := setupRepo(t)
			writeFile(t, st, ".spec/config.yml", "drift_review: "+value+"\nagent_cmd: nonexistent-review-agent\n")
			err := cmdDrift(strings.NewReader(""), io.Discard, io.Discard, []string{"--review"})
			if err == nil || !strings.Contains(err.Error(), "want ask, auto, or none") {
				t.Fatalf("expected policy diagnostic, got %v", err)
			}
		})
	}
}

func TestDriftProvenanceExplicitAndInferred(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	// inferred.go travels with the spec repeatedly but is never covered.
	s := liveFeature(t, st, "prov", "app.go")
	writeFile(t, st, "app.go", "package app\n")
	writeFile(t, st, "inferred.go", "package app\n")
	commit("spec + code")
	editSpecBody(t, st, s)
	writeFile(t, st, "inferred.go", "package app // 2\n")
	commit("spec + code again")
	// newer code changes: app.go (explicit) and inferred.go (strong, uncovered)
	writeFile(t, st, "app.go", "package app // 3\n")
	writeFile(t, st, "inferred.go", "package app // 3\n")
	commit("change both")
	d := loadGitDrift(st.Root).Drift(*st.Get(s.ID()))
	if d == nil || !containsStr(d.Files, "app.go") {
		t.Fatalf("explicit change not flagged: %+v", d)
	}
	if containsStr(d.Files, "inferred.go") {
		t.Fatalf("uncovered file must not drive staleness: %v", d.Files)
	}
	if !containsStr(d.InferredFiles, "inferred.go") {
		t.Fatalf("strong inferred-but-uncovered change missing: %v", d.InferredFiles)
	}
	var out bytes.Buffer
	printDrift(&out, d)
	if !strings.Contains(out.String(), "app.go (explicit)") || !strings.Contains(out.String(), "inferred.go (inferred)") {
		t.Fatalf("provenance labels missing:\n%s", out.String())
	}
}

func TestCoversInferWritesOnlyStrong(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "bulk")
	// strong.go travels with the spec twice
	writeFile(t, st, "strong.go", "package x\n")
	commit("spec + strong #1")
	editSpecBody(t, st, s)
	writeFile(t, st, "strong.go", "package x // 2\n")
	commit("spec + strong #2")
	// moderate.go only in the newest spec-touching commit
	editSpecBody(t, st, s)
	writeFile(t, st, "moderate.go", "package x\n")
	commit("spec + moderate")
	var out bytes.Buffer
	if err := cmdCovers(&out, []string{"--infer"}); err != nil {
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
	st := setupRepo(t)
	commit := gitInit(t, st)
	// covering.go is explicitly covered; inferred.go travels with the spec
	// but is never covered.
	s := liveFeature(t, st, "gap", "covering.go")
	writeFile(t, st, "covering.go", "package x\n")
	writeFile(t, st, "inferred.go", "package x\n")
	commit("spec + code")
	editSpecBody(t, st, s)
	writeFile(t, st, "inferred.go", "package x // 2\n")
	commit("spec + inferred #2")
	// Only inferred.go changes; the explicit file stays put.
	writeFile(t, st, "inferred.go", "package x // 3\n")
	commit("inferred again")
	stale, gaps, uncovered := loadGitDrift(st.Root).SystemDrift(st, loadConfig(st.Root))
	if len(uncovered) != 0 {
		t.Fatalf("unexpected uncovered: %v", uncovered)
	}
	if len(stale) != 0 {
		t.Fatalf("inferred-only gap must not count as stale: %+v", stale[0])
	}
	if len(gaps) != 1 || gaps[0].Spec.ID() != s.ID() || !containsStr(gaps[0].InferredFiles, "inferred.go") {
		t.Fatalf("expected one inferred gap for %s, got %+v", s.ID(), gaps)
	}
	var out bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "coverage gap") || !strings.Contains(out.String(), "advisory, not drift") {
		t.Fatalf("human output should show gap without drift:\n%s", out.String())
	}
}

func TestDriftJSONCoverageGaps(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "jg", "covering.go")
	writeFile(t, st, "covering.go", "package x\n")
	writeFile(t, st, "inferred.go", "package x\n")
	commit("spec + code")
	editSpecBody(t, st, s)
	writeFile(t, st, "inferred.go", "package x // 2\n")
	commit("spec + inferred #2")
	writeFile(t, st, "inferred.go", "package x // 3\n")
	commit("inferred again")
	var buf bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &buf, io.Discard, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res driftJSON
	decodeJSON(t, buf.Bytes(), &res)
	if len(res.Specs) != 0 {
		t.Fatalf("inferred gap must not appear in specs: %+v", res.Specs)
	}
	if len(res.CoverageGaps) != 1 || !containsStr(res.CoverageGaps[0].InferredFiles, "inferred.go") {
		t.Fatalf("coverage_gaps: %+v", res.CoverageGaps)
	}
}

// TestDriftLoadIsScoped guards FEAT-110: drift must not walk whole-repo
// history. A commit that touches neither specs/ nor covered code is never
// selected, yet inference still sees an uncovered file co-changed with the
// spec (because --full-diff expands the commits that *are* selected).
func TestDriftLoadIsScoped(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "scope", "app.go")
	writeFile(t, st, "app.go", "package app\n")
	commit("spec + app")
	// A no-spec commit touching only unrelated code must not be selected; a
	// whole-repo walk would include it.
	writeFile(t, st, "unrelated.go", "package x\n")
	commit("unrelated churn, no spec")
	g := loadGitDrift(st.Root)
	for _, c := range g.Commits {
		if containsStr(c.Files, "unrelated.go") {
			t.Fatalf("scoped loader selected a commit that touches no spec or covered path: %v", c.Files)
		}
	}
	// An uncovered file landed in a spec-touching commit is still inferred.
	editSpecBody(t, st, s)
	writeFile(t, st, "cochanged.go", "package x\n")
	commit("spec + uncovered code")
	got := loadGitDrift(st.Root).InferCovers(*st.Get(s.ID()))
	if !containsStr(got, "cochanged.go") {
		t.Fatalf("scoped inference dropped an uncovered co-changed file: %v", got)
	}
}
