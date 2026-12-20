package cmdreview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func runDiff(t *testing.T, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	code := cli.ExitStatus(CmdDiff(&out, args), &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("spec diff %v: exit %d, stderr %s", args, code, stderr.String())
	}
	return out.String()
}

func assertShortDiff(t *testing.T, want string, args ...string) {
	t.Helper()
	if got := runDiff(t, append([]string{"--short"}, args...)...); got != want {
		t.Fatalf("spec diff --short %v:\n%s\nwant:\n%s", args, got, want)
	}
}

func readDiffReport(t *testing.T, args ...string) diffReport {
	t.Helper()
	raw := runDiff(t, append([]string{"--json"}, args...)...)
	var r diffReport
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatalf("not one JSON report: %v\n%s", err, raw)
	}
	return r
}

func assertDiffPaths(t *testing.T, r diffReport, want ...string) {
	t.Helper()
	paths := make([]string, 0, len(r.Files))
	for _, f := range r.Files {
		paths = append(paths, f.Path)
	}
	if !reflect.DeepEqual(paths, want) || r.Summary.Total != len(want) {
		t.Fatalf("paths = %q, total = %d; want %q", paths, r.Summary.Total, want)
	}
}

func diffReportFileAt(t *testing.T, r diffReport, path string) diffReportFile {
	t.Helper()
	for _, f := range r.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("report has no file %q: %+v", path, r.Files)
	return diffReportFile{}
}

func AssertDiffText(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(text, s) {
			t.Errorf("output missing %q (len = %d)", s, len(text))
		}
	}
}

func TestSplitDiffInventoryPatch(t *testing.T) {
	inventory := ":100644 100644 0123456789abcdef0123456789abcdef01234567 0000000000000000000000000000000000000000 M\x00f\x001\t1\tf\x00"
	patch := "diff --git a/f b/f\n@@ -1 +1 @@\n-a\n+b\n"
	gotInventory, gotPatch, err := splitDiffInventoryPatch(inventory+"\x00"+patch, true)
	if err != nil || gotInventory != inventory || gotPatch != patch {
		t.Fatalf("split = (%q, %q, %v); want (%q, %q, nil)", gotInventory, gotPatch, err, inventory, patch)
	}
	gotInventory, gotPatch, err = splitDiffInventoryPatch(inventory, false)
	if err != nil || gotInventory != inventory || gotPatch != "" {
		t.Fatalf("inventory-only split = (%q, %q, %v)", gotInventory, gotPatch, err)
	}
	if _, _, err := splitDiffInventoryPatch(inventory, true); err == nil {
		t.Fatal("missing patch separator should fail")
	}
}

// Git normally detects renames, not copies, for these selections. Raw input
// exercises copy records, future status codes, and duplicate paths directly.
func TestSpecDiffShortRawStatuses(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, "specs/features/FEAT-001.md", testutil.DiffSpecDoc("FEAT-001", "feature", "implemented", "source.go"))
	raw := ":100644 120000 old new T\x00typed\x00" +
		":100644 100644 old new X\x00future\x00" +
		":000000 000000 zero zero U\x00conflict\x00" +
		":100644 100644 old current M\x00conflict\x00" +
		":100644 100644 old current M\x00source.go\x00" +
		":100644 100644 old copied C100\x00source.go\x00.spec/one\t\"\x00" +
		":100644 100644 old copied C090\x00source.go\x00.spec/two\x00" +
		":000000 000000 zero zero U\x00.spec/two\x00"
	var d selectedGitDiff
	if err := d.readInventory(raw, ""); err != nil {
		t.Fatal(err)
	}
	r, err := buildDiffReport(st, diffSelection{}, d)
	if err != nil {
		t.Fatal(err)
	}
	want := `C ".spec/one\t\""  copy-to "source.go"; workflow
U ".spec/two"  workflow
U "conflict"  uncovered
? "future"  uncovered
C "source.go"  copy-from ".spec/one\t\""; covering: FEAT-001; updated: none
T "typed"  uncovered
blocked: ` + r.Readiness.Reason + "\n"
	var out bytes.Buffer
	if err := r.writeShort(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != want {
		t.Fatalf("short output:\n%s\nwant:\n%s", &out, want)
	}
	for _, p := range d.paths {
		if (p.path == "source.go" || p.path == "conflict") && (p.old || p.blob != "current") {
			t.Errorf("change status overrode metadata-side selection: %+v", p)
		}
	}
}

func TestSpecDiffCollectsInventoryAndPatchInOneGitDiff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-based git wrapper")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "tracked", "before\n")
	commit("initial commit")
	testutil.WriteFile(t, st, "tracked", "after\n")
	testutil.WriteFile(t, st, "untracked", "new\n")

	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "diff-invocations")
	wrapper := "#!/bin/sh\n" +
		"for a in \"$@\"; do\n" +
		"  if [ \"$a\" = diff ]; then echo diff >> " + testutil.ShellQuoteForTest(log) + "; fi\n" +
		"done\n" +
		"exec " + testutil.ShellQuoteForTest(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := runDiff(t, "--json", "--patch")
	AssertDiffText(t, out, `"path":"tracked"`, `"path":"untracked"`, "+after", "+new")
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(strings.TrimSpace(string(data)), "\n"); len(got) != 1 {
		t.Fatalf("inventory and patch used %d git diff processes; want 1 (%q)", len(got), got)
	}
	assertShortDiff(t, `M "tracked"  uncovered
? "untracked"  uncovered
blocked: behavior files changed; no project/feature spec update; governing-spec correlation: 0/0 covered behavior files (advisory; spec commit needs the governing spec update or an appropriate spec-neutral attestation or exemption)
`)
	data, err = os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "diff\ndiff\n" {
		t.Fatalf("short output should use one additional git diff, log = %q", data)
	}
}

func TestSpecDiffClean(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)("initial commit")
	AssertDiffText(t, runDiff(t), "Diff: working tree vs HEAD — 0 file(s)", "No changes.", "Readiness:")
	raw := runDiff(t, "--json")
	AssertDiffText(t, raw, `"files":[]`, `"spec_updates":[]`, `"uncovered_behavior":[]`, `"covered_behavior_files":0`, `"covered_behavior_files_with_updated_covering_spec":0`, `"reason":"no changes`)
	if strings.Contains(raw, `"patch"`) {
		t.Fatal("patch field present without --patch")
	}
	for _, args := range [][]string{{}, {"--staged"}, {"--base=HEAD"}} {
		assertShortDiff(t, "ready\n", args...)
		r := readDiffReport(t, append(args, "--patch")...)
		if r.Summary != (diffSummaryCounts{}) || r.Readiness.BehaviorChanged || r.Readiness.ProjectOrFeatureSpecUpdated || r.Patch == nil || *r.Patch != "" {
			t.Fatalf("unexpected clean report for %v: %+v", args, r)
		}
	}
}

func TestSpecDiffSelectsNetWorkingTreeIndexOrMergeBase(t *testing.T) {
	st := repofixture.Setup(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "tracked", "original tracked\n")
	testutil.WriteFile(t, st, "restored", "original restored\n")
	testutil.WriteFile(t, st, "recreated", "original recreated\n")
	testutil.WriteFile(t, st, "undo", "original undo\n")
	testutil.WriteFile(t, st, ".gitignore", "ignored\n")
	commit("first")
	testutil.Git(t, st, "checkout", "-b", "other")
	testutil.WriteFile(t, st, "only-on-other", "different branch\n")
	commit("other change")
	testutil.Git(t, st, "checkout", "-b", "topic", "HEAD~")
	testutil.WriteFile(t, st, "committed", "on current branch\n")
	commit("topic change")
	testutil.WriteFile(t, st, "staged", "in index\n")
	testutil.WriteFile(t, st, "undo", "staged but then undone\n")
	testutil.Git(t, st, "add", "staged", "undo")
	testutil.Git(t, st, "rm", "restored", "recreated")
	testutil.WriteFile(t, st, "tracked", "modified in working tree\n")
	testutil.WriteFile(t, st, "staged", "not just in index\n")
	testutil.WriteFile(t, st, "restored", "original restored\n")
	testutil.WriteFile(t, st, "recreated", "recreated differently\n")
	testutil.WriteFile(t, st, "undo", "original undo\n")
	testutil.WriteFile(t, st, "untracked", "new work\n")
	testutil.WriteFile(t, st, "ignored", "should not be reported\n")

	work := readDiffReport(t, "--patch")
	assertDiffPaths(t, work, "recreated", "staged", "tracked", "untracked")
	if work.Source != "working_tree" || work.Base != "" || work.Staged || work.Summary.Additions != 4 || work.Summary.Deletions != 2 {
		t.Fatalf("unexpected working-tree summary: %+v", work)
	}
	patch := *work.Patch
	AssertDiffText(t, patch, "-original recreated\n+recreated differently", "+not just in index", "+modified in working tree", "+new work")
	if strings.Count(patch, "diff --git a/recreated b/recreated") != 1 || strings.Contains(patch, "restored") {
		t.Fatal("patch shows more than the net changes")
	}

	staged := readDiffReport(t, "--staged", "--patch")
	assertDiffPaths(t, staged, "recreated", "restored", "staged", "undo")
	if staged.Source != "staged" || staged.Base != "" || !staged.Staged {
		t.Fatalf("wrong selection: %+v", staged)
	}
	AssertDiffText(t, *staged.Patch, "+in index", "+staged but then undone", "-original restored")
	if strings.Contains(*staged.Patch, "recreated differently") || strings.Contains(*staged.Patch, "not just in index") {
		t.Fatal("index patch includes working-tree content")
	}

	base := readDiffReport(t, "--base", "other", "--patch")
	assertDiffPaths(t, base, "committed")
	if base.Source != "base" || base.Base != "other" || base.Staged {
		t.Fatalf("wrong selection: %+v", base)
	}
	AssertDiffText(t, *base.Patch, "+on current branch")

	assertShortDiff(t, `M "recreated"  uncovered
A "staged"  uncovered
M "tracked"  uncovered
? "untracked"  uncovered
blocked: `+work.Readiness.Reason+"\n")
	assertShortDiff(t, `D "recreated"  uncovered
D "restored"  uncovered
A "staged"  uncovered
M "undo"  uncovered
blocked: `+staged.Readiness.Reason+"\n", "--staged")
	assertShortDiff(t, `A "committed"  uncovered
blocked: `+base.Readiness.Reason+"\n", "--base", "other")
}

func TestSpecDiffUnborn(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			t.Setenv("GIT_DEFAULT_HASH", format)
			testutil.GitInit(t, st) // deliberately no commit or index
			if r := readDiffReport(t, "--staged"); r.Summary.Total != 0 {
				t.Fatalf("missing index should be clean: %+v", r.Files)
			}
			if r := readDiffReport(t); r.Summary.Total == 0 {
				t.Fatal("working tree should include untracked files even without an index")
			}
			testutil.Git(t, st, "add", "-A")
			testutil.WriteFile(t, st, "indexed", "new index entry\n")
			testutil.Git(t, st, "add", "indexed")
			testutil.WriteFile(t, st, "loose", "new untracked file\n")
			for _, args := range [][]string{{"--patch"}, {"--staged", "--patch"}} {
				r := readDiffReport(t, args...)
				AssertDiffText(t, *r.Patch, "+new index entry")
				if got := strings.Contains(*r.Patch, "+new untracked file"); got == r.Staged {
					t.Fatalf("untracked file selection mismatch: staged=%v, present=%v", r.Staged, got)
				}
			}
			AssertDiffText(t, runDiff(t), "working tree vs empty tree")
			assertDiffFailure(t, "--base requires at least one commit", "--base", "HEAD")
			assertDiffFailure(t, "--base requires at least one commit", "--short", "--base", "HEAD")
		})
	}
}

func TestSpecDiffCoverageAndReadiness(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "specs/project/PROJ-001.md", testutil.DiffSpecDoc("PROJ-001", "project", "accepted", "src/"))
	testutil.WriteFile(t, st, "specs/features/FEAT-013.md", testutil.DiffSpecDoc("FEAT-013", "feature", "draft", "src/logic.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-007.md", testutil.DiffSpecDoc("FEAT-007", "feature", "implemented", "src/*.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-222.md", testutil.DiffSpecDoc("FEAT-222", "feature", "deprecated", "src/"))
	testutil.WriteFile(t, st, "specs/features/FEAT-223.md", testutil.DiffSpecDoc("FEAT-223", "feature", "rejected", "src/"))
	testutil.WriteFile(t, st, "specs/archive/features/FEAT-224.md", testutil.DiffSpecDoc("FEAT-224", "feature", "implemented", "src/"))
	testutil.WriteFile(t, st, "specs/adr/ADR-001.md", testutil.DiffSpecDoc("ADR-001", "adr", "accepted", "src/, .spec/"))
	testutil.WriteFile(t, st, "specs/tasks/TASK-003.md", testutil.DiffSpecDoc("TASK-003", "task", "accepted", "notes.txt, src/logic.go, specs/, .spec/"))
	commit("coverage metadata")
	testutil.WriteFile(t, st, "src/logic.go", "new covered behavior\n")
	testutil.WriteFile(t, st, "notes.txt", "execution only\n")
	testutil.WriteFile(t, st, "specs.yml", "outside the spec dir\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-090-bad.md", "---\nid: FEAT-090\ntype: feature\nno closing delimiter\n")
	testutil.WriteFile(t, st, "specs/.spec/note.txt", "spec first\n")
	testutil.WriteFile(t, st, "specs/tasks/TASK-003.md", testutil.DiffSpecDoc("TASK-003", "task", "implemented", "notes.txt, src/logic.go, specs/, .spec/"))
	testutil.WriteFile(t, st, ".spec/specs/note.txt", "workflow first\n")

	r := readDiffReport(t)
	assertDiffPaths(t, r, ".spec/specs/note.txt", "notes.txt", "specs.yml", "specs/.spec/note.txt", "specs/features/FEAT-090-bad.md", "specs/tasks/TASK-003.md", "src/logic.go")
	if !reflect.DeepEqual(r.UncoveredBehavior, []string{"notes.txt", "specs.yml"}) || r.Summary.Total != 7 || r.Summary.Covered != 1 || r.Summary.Uncovered != 2 || r.Summary.Behavior != 3 || r.Summary.SpecUpdate != 3 || r.Summary.SpecWorkflow != 1 {
		t.Fatalf("wrong classifications: %+v", r)
	}
	if f := r.Files[6]; !reflect.DeepEqual(f.CoveringSpecs, []string{"FEAT-007", "FEAT-013", "PROJ-001"}) || !reflect.DeepEqual(f.ExecutionSpecs, []string{"TASK-003"}) {
		t.Fatalf("wrong governing or task coverage: %+v", f)
	}
	if f := r.Files[1]; len(f.CoveringSpecs) != 0 || !reflect.DeepEqual(f.ExecutionSpecs, []string{"TASK-003"}) {
		t.Fatalf("wrong task-only coverage: %+v", f)
	}
	if r.Files[0].Classification != "spec_workflow" || r.Files[3].Classification != "spec_update" || len(r.Files[0].ExecutionSpecs) != 0 || len(r.Files[3].ExecutionSpecs) != 0 {
		t.Fatalf("wrong process-file precedence: %+v", r.Files)
	}
	if r.SpecUpdates[1] != (diffSpecUpdateInfo{Path: "specs/features/FEAT-090-bad.md"}) || r.SpecUpdates[2].Status != "implemented" || r.SpecUpdates[2].Type != "task" {
		t.Fatalf("wrong spec update metadata: %+v", r.SpecUpdates)
	}
	if !r.Readiness.BehaviorChanged || r.Readiness.ProjectOrFeatureSpecUpdated || r.Patch != nil {
		t.Fatalf("unexpected readiness or patch: %+v", r)
	}
	text := runDiff(t)
	AssertDiffText(t, text, "src/logic.go — FEAT-007, FEAT-013, PROJ-001 (execution: TASK-003)",
		"Execution coverage only:\n  notes.txt — TASK-003", "Uncovered behavior:\n  notes.txt\n  specs.yml",
		"no project/feature spec update", "spec commit", "spec-neutral attestation or exemption")
	if strings.Contains(text, "diff --git") {
		t.Fatal("patch printed without --patch")
	}

	// A valid project update is a mechanical signal even if other files
	// still have no governing coverage.
	testutil.WriteFile(t, st, "specs/project/PROJ-001.md", testutil.DiffSpecDoc("PROJ-001", "project", "implemented", "src/"))
	r = readDiffReport(t)
	if !r.Readiness.ProjectOrFeatureSpecUpdated || r.Summary.Uncovered != 2 {
		t.Fatalf("unexpected report with governing update: %+v", r)
	}
	AssertDiffText(t, r.Readiness.Reason, "update present", "advisory", "spec commit enforces")

	testutil.Git(t, st, "add", "specs", ".spec")
	r = readDiffReport(t, "--staged")
	if r.Readiness.BehaviorChanged || !r.Readiness.ProjectOrFeatureSpecUpdated || len(r.UncoveredBehavior) != 0 {
		t.Fatalf("unexpected process-only report: %+v", r)
	}
	short := runDiff(t, "--short", "--staged")
	AssertDiffText(t, short, "  spec\n", "  workflow\n")
	if !strings.HasSuffix(short, "\nready\n") || strings.Contains(short, "uncovered") {
		t.Fatalf("spec/process-only short diff:\n%s", short)
	}
	AssertDiffText(t, r.Readiness.Reason, "spec/process-only diff")
}

func TestSpecDiffCorrelatesCoveringSpecUpdates(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "specs/features/FEAT-101.md", testutil.DiffSpecDoc("FEAT-101", "feature", "draft", "foo.go, multi.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-102.md", testutil.DiffSpecDoc("FEAT-102", "feature", "accepted", "bar.go, multi.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-103.md", testutil.DiffSpecDoc("FEAT-103", "feature", "implemented", "stale.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-120.md", testutil.DiffSpecDoc("FEAT-120", "feature", "draft", "unrelated.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-130.md", testutil.DiffSpecDoc("FEAT-130", "feature", "implemented", "malformed.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-131.md", testutil.DiffSpecDoc("FEAT-131", "feature", "implemented", "missingstatus.go"))
	testutil.WriteFile(t, st, "specs/tasks/FEAT-132.md", testutil.DiffSpecDoc("FEAT-132", "feature", "implemented", "wrongdir.go"))
	testutil.WriteFile(t, st, "specs/tasks/TASK-101.md", testutil.DiffSpecDoc("TASK-101", "task", "accepted", "foo.go, task-only.go"))
	commit("coverage metadata")

	testutil.WriteFile(t, st, "foo.go", "foo v1\n")
	testutil.WriteFile(t, st, "stale.go", "stale v1\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-120.md", testutil.DiffSpecDoc("FEAT-120", "feature", "implemented", "unrelated.go"))
	unrelatedOnly := readDiffReport(t)
	for _, path := range []string{"foo.go", "stale.go"} {
		f := diffReportFileAt(t, unrelatedOnly, path)
		if len(f.UpdatedCoveringSpecs) != 0 || f.GoverningSpecUpdated {
			t.Fatalf("unrelated spec update correlated with %s: %+v", path, f)
		}
	}
	if !unrelatedOnly.Readiness.ProjectOrFeatureSpecUpdated || unrelatedOnly.Readiness.CoveredBehaviorFiles != 2 || unrelatedOnly.Readiness.CoveredBehaviorFilesWithUpdatedCoveringSpec != 0 {
		t.Fatalf("unexpected unrelated-update readiness: %+v", unrelatedOnly.Readiness)
	}
	AssertDiffText(t, unrelatedOnly.Readiness.Reason, "governing-spec correlation: 0/2 covered behavior files")

	testutil.WriteFile(t, st, "bar.go", "bar v1\n")
	testutil.WriteFile(t, st, "multi.go", "multi v1\n")
	testutil.WriteFile(t, st, "task-only.go", "task only\n")
	testutil.WriteFile(t, st, "uncovered.go", "uncovered\n")
	testutil.WriteFile(t, st, "malformed.go", "malformed coverage\n")
	testutil.WriteFile(t, st, "missingstatus.go", "missing status coverage\n")
	testutil.WriteFile(t, st, "wrongdir.go", "wrong directory coverage\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-101.md", testutil.DiffSpecDoc("FEAT-101", "feature", "implemented", "foo.go, multi.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-102.md", testutil.DiffSpecDoc("FEAT-102", "feature", "implemented", "bar.go, multi.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-130.md", "---\ntype: feature\nstatus: implemented\ncovers: [malformed.go]\n---\n# Missing id\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-131.md", "---\nid: FEAT-131\ntype: feature\ncovers: [missingstatus.go]\n---\n# Missing status\n")
	testutil.WriteFile(t, st, "specs/tasks/FEAT-132.md", testutil.DiffSpecDoc("FEAT-132", "feature", "accepted", "wrongdir.go"))
	testutil.WriteFile(t, st, "specs/tasks/TASK-101.md", testutil.DiffSpecDoc("TASK-101", "task", "implemented", "foo.go, task-only.go"))

	r := readDiffReport(t)
	assertCorrelation := func(path string, want []string) {
		t.Helper()
		f := diffReportFileAt(t, r, path)
		if !reflect.DeepEqual(f.UpdatedCoveringSpecs, want) || f.GoverningSpecUpdated != (len(want) > 0) {
			t.Errorf("%s correlation = %q/%v; want %q/%v", path, f.UpdatedCoveringSpecs, f.GoverningSpecUpdated, want, len(want) > 0)
		}
	}
	assertCorrelation("foo.go", []string{"FEAT-101"})
	assertCorrelation("bar.go", []string{"FEAT-102"})
	assertCorrelation("multi.go", []string{"FEAT-101", "FEAT-102"})
	assertCorrelation("stale.go", []string{})
	assertCorrelation("malformed.go", []string{})
	assertCorrelation("missingstatus.go", []string{})
	assertCorrelation("wrongdir.go", []string{})
	assertCorrelation("task-only.go", []string{})
	assertCorrelation("uncovered.go", []string{})
	if f := diffReportFileAt(t, r, "foo.go"); !reflect.DeepEqual(f.ExecutionSpecs, []string{"TASK-101"}) {
		t.Fatalf("foo execution coverage missing: %+v", f)
	}
	if f := diffReportFileAt(t, r, "task-only.go"); len(f.CoveringSpecs) != 0 || !reflect.DeepEqual(r.UncoveredBehavior, []string{"task-only.go", "uncovered.go"}) {
		t.Fatalf("task-only/uncovered classification changed: file %+v uncovered %q", f, r.UncoveredBehavior)
	}
	for _, path := range []string{"specs/features/FEAT-101.md", "specs/tasks/TASK-101.md"} {
		f := diffReportFileAt(t, r, path)
		if len(f.UpdatedCoveringSpecs) != 0 || f.GoverningSpecUpdated {
			t.Fatalf("non-behavior entry has correlation: %+v", f)
		}
	}
	if r.Readiness.CoveredBehaviorFiles != 7 || r.Readiness.CoveredBehaviorFilesWithUpdatedCoveringSpec != 3 {
		t.Fatalf("wrong aggregate correlation: %+v", r.Readiness)
	}
	AssertDiffText(t, r.Readiness.Reason, "project/feature spec update present", "governing-spec correlation: 3/7 covered behavior files", "advisory", "spec commit enforces")

	text := runDiff(t)
	AssertDiffText(t, text,
		"foo.go — FEAT-101 (execution: TASK-101) (updated: FEAT-101)",
		"multi.go — FEAT-101, FEAT-102 (updated: FEAT-101, FEAT-102)",
		"stale.go — FEAT-103 (no covering spec update)",
		"malformed.go — FEAT-130 (no covering spec update)",
		"missingstatus.go — FEAT-131 (no covering spec update)",
		"wrongdir.go — FEAT-132 (no covering spec update)",
		"governing-spec correlation: 3/7 covered behavior files")
	raw := runDiff(t, "--json")
	AssertDiffText(t, raw, `"updated_covering_specs":[]`, `"governing_spec_updated":false`, `"covered_behavior_files":7`, `"covered_behavior_files_with_updated_covering_spec":3`)
}

func TestSpecDiffCompactsSharedCoverageInHumanOutput(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	for i := 1; i <= 5; i++ {
		covers := "shared.go"
		if i <= 4 {
			covers += ", narrow.go"
		}
		testutil.WriteFile(t, st, fmt.Sprintf("specs/features/FEAT-2%02d.md", i), testutil.DiffSpecDoc(fmt.Sprintf("FEAT-2%02d", i), "feature", "implemented", covers))
	}
	for i := 1; i <= 5; i++ {
		covers := "shared.go, taskshared.go"
		if i <= 4 {
			covers += ", tasknarrow.go"
		}
		testutil.WriteFile(t, st, fmt.Sprintf("specs/tasks/TASK-2%02d.md", i), testutil.DiffSpecDoc(fmt.Sprintf("TASK-2%02d", i), "task", "implemented", covers))
	}
	commit("shared coverage")
	for _, path := range []string{"shared.go", "narrow.go", "taskshared.go", "tasknarrow.go"} {
		testutil.WriteFile(t, st, path, path+" contents\n")
	}

	r := readDiffReport(t)
	shared := diffReportFileAt(t, r, "shared.go")
	if len(shared.CoveringSpecs) != 5 || len(shared.ExecutionSpecs) != 5 {
		t.Fatalf("JSON coverage lost shared IDs: %+v", shared)
	}
	narrow := diffReportFileAt(t, r, "narrow.go")
	if len(narrow.CoveringSpecs) != 4 {
		t.Fatalf("JSON coverage lost narrow IDs: %+v", narrow)
	}
	taskShared := diffReportFileAt(t, r, "taskshared.go")
	if len(taskShared.CoveringSpecs) != 0 || len(taskShared.ExecutionSpecs) != 5 {
		t.Fatalf("JSON execution coverage lost IDs: %+v", taskShared)
	}
	if !r.Readiness.BehaviorChanged || r.Readiness.ProjectOrFeatureSpecUpdated {
		t.Fatalf("coverage compaction changed readiness: %+v", r.Readiness)
	}
	if !reflect.DeepEqual(r.UncoveredBehavior, []string{"tasknarrow.go", "taskshared.go"}) {
		t.Fatalf("coverage compaction changed uncovered classification: %q", r.UncoveredBehavior)
	}

	text := runDiff(t)
	AssertDiffText(t, text,
		"shared.go — 5 governing specs (shared coverage) (execution: 5 execution specs (shared coverage)) (no covering spec update)",
		"narrow.go — FEAT-201, FEAT-202, FEAT-203, FEAT-204 (no covering spec update)",
		"taskshared.go — 5 execution specs (shared coverage)",
		"tasknarrow.go — TASK-201, TASK-202, TASK-203, TASK-204")
	for _, unwanted := range []string{"shared.go — FEAT-201", "taskshared.go — TASK-201"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("shared coverage was not compacted: %q\n%s", unwanted, text)
		}
	}
	raw := runDiff(t, "--json")
	AssertDiffText(t, raw, `"FEAT-205"`, `"TASK-205"`)

	patched := readDiffReport(t, "--patch")
	if patched.Patch == nil || !strings.Contains(*patched.Patch, "shared.go contents") {
		t.Fatalf("coverage compaction changed patch output: %+v", patched.Patch)
	}

	testutil.WriteFile(t, st, "specs/features/FEAT-205.md", testutil.DiffSpecDoc("FEAT-205", "feature", "accepted", "shared.go"))
	correlated := readDiffReport(t)
	if f := diffReportFileAt(t, correlated, "shared.go"); !reflect.DeepEqual(f.UpdatedCoveringSpecs, []string{"FEAT-205"}) {
		t.Fatalf("compacted coverage lost correlation data: %+v", f)
	}
	AssertDiffText(t, runDiff(t, "--short"),
		`? "shared.go"  covering: FEAT-201, FEAT-202, FEAT-203, FEAT-204, FEAT-205; updated: FEAT-205`+"\n",
		`? "narrow.go"  covering: FEAT-201, FEAT-202, FEAT-203, FEAT-204; updated: none`+"\n",
		`? "taskshared.go"  uncovered`+"\n",
		"\nready\n")
	AssertDiffText(t, runDiff(t), "shared.go — 5 governing specs (shared coverage) (execution: 5 execution specs (shared coverage)) (updated: FEAT-205)")

	for i := 1; i <= 4; i++ {
		testutil.WriteFile(t, st, fmt.Sprintf("specs/features/FEAT-2%02d.md", i), testutil.DiffSpecDoc(fmt.Sprintf("FEAT-2%02d", i), "feature", "accepted", "shared.go, narrow.go"))
	}
	manyUpdated := readDiffReport(t)
	if f := diffReportFileAt(t, manyUpdated, "shared.go"); len(f.UpdatedCoveringSpecs) != 5 {
		t.Fatalf("JSON lost updated covering IDs: %+v", f)
	}
	AssertDiffText(t, runDiff(t, "--short"),
		`? "shared.go"  covering: FEAT-201, FEAT-202, FEAT-203, FEAT-204, FEAT-205; updated: FEAT-201, FEAT-202, FEAT-203, FEAT-204, FEAT-205`+"\n")
	text = runDiff(t)
	AssertDiffText(t, text, "shared.go — 5 governing specs (shared coverage) (execution: 5 execution specs (shared coverage)) (updated: 5 covering specs)")
	if strings.Contains(text, "shared.go — 5 governing specs (shared coverage) (execution: 5 execution specs (shared coverage)) (updated: FEAT-201") {
		t.Fatalf("updated covering IDs were not compacted:\n%s", text)
	}
}

func TestSpecDiffCorrelationAdditionRenameDeletionStagedAndBase(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "renamed.go", "renamed behavior\n")
	testutil.WriteFile(t, st, "deleted.go", "deleted coverage behavior\n")
	testutil.WriteFile(t, st, "renmalformed.go", "rename malformed behavior\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-140-old.md", testutil.DiffSpecDoc("FEAT-140", "feature", "implemented", "renamed.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-180-old.md", testutil.DiffSpecDoc("FEAT-180", "feature", "implemented", "renmalformed.go"))
	testutil.WriteFile(t, st, "specs/features/FEAT-150.md", testutil.DiffSpecDoc("FEAT-150", "feature", "implemented", "deleted.go"))
	commit("initial coverage")

	testutil.WriteFile(t, st, "renamed.go", "renamed behavior v2\n")
	testutil.WriteFile(t, st, "deleted.go", "deleted coverage behavior v2\n")
	testutil.WriteFile(t, st, "renmalformed.go", "rename malformed behavior v2\n")
	testutil.WriteFile(t, st, "added.go", "addition behavior\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-160.md", testutil.DiffSpecDoc("FEAT-160", "feature", "draft", "added.go"))
	testutil.Git(t, st, "mv", "specs/features/FEAT-140-old.md", "specs/features/FEAT-140-new.md")
	testutil.Git(t, st, "mv", "specs/features/FEAT-180-old.md", "specs/features/FEAT-180-new.md")
	testutil.WriteFile(t, st, "specs/features/FEAT-180-new.md", "---\nid: FEAT-180\ntype: feature\ncovers: [renmalformed.go]\n---\n# Missing status\n")
	if err := os.Remove(filepath.Join(st.Root, "specs/features/FEAT-150.md")); err != nil {
		t.Fatal(err)
	}

	r := readDiffReport(t)
	assert := func(path string, want []string) {
		t.Helper()
		f := diffReportFileAt(t, r, path)
		if !reflect.DeepEqual(f.UpdatedCoveringSpecs, want) || f.GoverningSpecUpdated != (len(want) > 0) {
			t.Errorf("%s correlation = %q/%v; want %q", path, f.UpdatedCoveringSpecs, f.GoverningSpecUpdated, want)
		}
	}
	assert("added.go", []string{"FEAT-160"})
	assert("renamed.go", []string{"FEAT-140"})
	assert("renmalformed.go", []string{})
	assert("deleted.go", []string{})
	if f := diffReportFileAt(t, r, "deleted.go"); len(f.CoveringSpecs) != 0 {
		t.Fatalf("deleted spec still contributes current coverage: %+v", f)
	}
	if !r.Readiness.ProjectOrFeatureSpecUpdated {
		t.Fatal("deleted/renamed/added spec updates should preserve the legacy presence signal")
	}

	testutil.WriteFile(t, st, "staged.go", "staged behavior\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-170.md", testutil.DiffSpecDoc("FEAT-170", "feature", "draft", "staged.go"))
	testutil.Git(t, st, "add", "staged.go", "specs/features/FEAT-170.md")
	staged := readDiffReport(t, "--staged")
	AssertDiffText(t, runDiff(t, "--short", "--staged"), `A "staged.go"  covering: FEAT-170; updated: FEAT-170`+"\n", "\nready\n")
	if f := diffReportFileAt(t, staged, "staged.go"); !reflect.DeepEqual(f.UpdatedCoveringSpecs, []string{"FEAT-170"}) || staged.Readiness.CoveredBehaviorFilesWithUpdatedCoveringSpec != 1 {
		t.Fatalf("staged correlation mismatch: file %+v readiness %+v", f, staged.Readiness)
	}

	testutil.Git(t, st, "add", "-A")
	testutil.Git(t, st, "commit", "-q", "-m", "correlated changes")
	base := readDiffReport(t, "--base", "HEAD^")
	AssertDiffText(t, runDiff(t, "--short", "--base", "HEAD^"), `M "renamed.go"  covering: FEAT-140; updated: FEAT-140`+"\n", "\nready\n")
	for path, want := range map[string][]string{
		"added.go":   {"FEAT-160"},
		"renamed.go": {"FEAT-140"},
		"staged.go":  {"FEAT-170"},
		"deleted.go": {},
	} {
		f := diffReportFileAt(t, base, path)
		if !reflect.DeepEqual(f.UpdatedCoveringSpecs, want) {
			t.Errorf("base %s correlation = %q; want %q", path, f.UpdatedCoveringSpecs, want)
		}
	}
}

func TestSpecDiffSelectedSideSpecMetadataAndRenamePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows file names cannot contain control characters")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	old := "specs/features/FEAT-001 old\nname.md"
	new := " renamed\tbehavior.md "
	del := "specs/features/FEAT-002.md"
	upd := "specs/features/FEAT-003.md"
	testutil.WriteFile(t, st, old, testutil.DiffSpecDoc("FEAT-001", "feature", "implemented", "other/"))
	testutil.WriteFile(t, st, del, testutil.DiffSpecDoc("FEAT-002", "feature", "deprecated", "old/"))
	testutil.WriteFile(t, st, upd, testutil.DiffSpecDoc("FEAT-003", "feature", "accepted", "src/"))
	commit("original docs")
	testutil.Git(t, st, "mv", "--", old, new)
	testutil.Git(t, st, "rm", "--", del)
	testutil.WriteFile(t, st, upd, testutil.DiffSpecDoc("FEAT-003", "feature", "implemented", "src/"))
	commit("committed docs")
	testutil.WriteFile(t, st, upd, testutil.DiffSpecDoc("FEAT-003", "feature", "deprecated", "src/"))
	testutil.Git(t, st, "add", upd)
	testutil.WriteFile(t, st, upd, "not a spec anymore\n")

	r := readDiffReport(t, "--base", "HEAD^", "--patch")
	assertDiffPaths(t, r, new, old, del, upd)
	if !reflect.DeepEqual(r.UncoveredBehavior, []string{new}) || !r.Readiness.ProjectOrFeatureSpecUpdated {
		t.Fatalf("misclassified rename sides: %+v", r)
	}
	want := []diffSpecUpdateInfo{{Path: old, ID: "FEAT-001", Type: "feature", Status: "implemented"}, {Path: del, ID: "FEAT-002", Type: "feature", Status: "deprecated"}, {Path: upd, ID: "FEAT-003", Type: "feature", Status: "implemented"}}
	if !reflect.DeepEqual(r.SpecUpdates, want) {
		t.Fatalf("spec updates = %+v; want %+v", r.SpecUpdates, want)
	}
	AssertDiffText(t, *r.Patch, `rename from "specs/features/FEAT-001 old\nname.md"`, `rename to " renamed\tbehavior.md "`)
	AssertDiffText(t, runDiff(t, "--base", "HEAD^"), `"specs/features/FEAT-001 old\nname.md" — FEAT-001`, `" renamed\tbehavior.md "`)
	if r := readDiffReport(t, "--staged"); len(r.SpecUpdates) != 1 || r.SpecUpdates[0].Status != "deprecated" || !r.Readiness.ProjectOrFeatureSpecUpdated {
		t.Fatalf("staged metadata not from index: %+v", r)
	}
	if r := readDiffReport(t); len(r.SpecUpdates) != 1 || r.SpecUpdates[0].ID != "" || r.Readiness.ProjectOrFeatureSpecUpdated {
		t.Fatalf("malformed working-tree spec should be unresolved: %+v", r)
	}
}

func TestSpecDiffShortUntrackedEmbeddedRepo(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)("initial commit")
	nested := st
	nested.Root = filepath.Join(st.Root, "nested")
	if err := os.Mkdir(nested.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.GitInit(t, nested)("nested initial commit")
	r := readDiffReport(t)
	assertDiffPaths(t, r, "nested")
	assertShortDiff(t, `? "nested"  uncovered`+"\nblocked: "+r.Readiness.Reason+"\n")
}

func TestSpecDiffShortQuotesRenamePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows file names cannot contain control characters")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	old := ".spec/old\nname.md"
	new := " spaced \"quoted\"\tcafé.go "
	testutil.WriteFile(t, st, old, "original file contents\n")
	commit("original file")
	testutil.Git(t, st, "mv", "--", old, new)
	r := readDiffReport(t, "--staged")
	assertDiffPaths(t, r, new, old)
	if got := diffReportFileAt(t, r, old).diffChange; got != (diffChange{"R", "rename-from", new}) {
		t.Fatalf("JSON missing rename source metadata: %+v", got)
	}
	if got := diffReportFileAt(t, r, new).diffChange; got != (diffChange{"R", "rename-to", old}) {
		t.Fatalf("JSON missing rename destination metadata: %+v", got)
	}
	assertShortDiff(t, `R " spaced \"quoted\"\tcaf\u00e9.go "  rename-to ".spec/old\nname.md"; uncovered
R ".spec/old\nname.md"  rename-from " spaced \"quoted\"\tcaf\u00e9.go "; workflow
blocked: `+r.Readiness.Reason+"\n", "--staged")
}

func TestSpecDiffFullPatchWithUntrackedAndBinaryFiles(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "tracked.bin", "tracked\x00old binary content\n")
	commit("tracked binary")
	testutil.WriteFile(t, st, "tracked.bin", "tracked\x00new binary content\n")
	testutil.WriteFile(t, st, "loose.bin", "untracked\x00secret binary content\n")
	testutil.WriteFile(t, st, "big text", strings.Repeat("new text not truncated\n", reviewFileBudget/10)+"end of file")
	testutil.WriteFile(t, st, "empty", "")
	r := readDiffReport(t, "--patch")
	assertDiffPaths(t, r, "big text", "empty", "loose.bin", "tracked.bin")
	p := *r.Patch
	AssertDiffText(t, p, "diff --git a/big text b/big text", "new file mode", "+end of file", "\\ No newline at end of file",
		"diff --git a/empty b/empty", "Binary files /dev/null and b/loose.bin differ", "Binary files a/tracked.bin and b/tracked.bin differ")
	if r.Summary.Binary != 2 || len(p) <= reviewFileBudget || strings.Contains(p, "[spec review:") || strings.Contains(p, "binary content") || strings.Contains(p, "GIT binary patch") {
		t.Fatalf("patch should be complete for text and omit binary content; length = %d, binary count = %d", len(p), r.Summary.Binary)
	}
	AssertDiffText(t, runDiff(t, "--patch"), "Readiness:", "+end of file")
}

func assertDiffFailure(t *testing.T, diagnostic string, args ...string) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := cli.ExitStatus(CmdDiff(&out, args), &stderr)
	if code == 0 || out.Len() != 0 || !strings.Contains(stderr.String(), diagnostic) {
		t.Fatalf("spec diff %v: want failure mentioning %q; exit=%d stdout=%q stderr=%q", args, diagnostic, code, &out, &stderr)
	}
}

func TestSpecDiffDiagnostics(t *testing.T) {
	st := repofixture.Setup(t)
	assertDiffFailure(t, "requires a git worktree", "--json")
	assertDiffFailure(t, "requires a git worktree", "--short")
	assertDiffFailure(t, "--short cannot be combined with --json; omit --short", "--json", "--short")
	assertDiffFailure(t, "--short cannot be combined with --patch; omit --short", "--short", "--patch")
	testutil.GitInit(t, st)("initial commit")
	for _, tc := range []struct {
		diagnostic string
		args       []string
	}{
		{"mutually exclusive", []string{"--staged", "--base", "HEAD"}},
		{"requires a ref", []string{"--base"}},
		{"requires a ref", []string{"--base="}},
		{"requires a ref", []string{"--base", "--json"}},
		{"unexpected argument", []string{"--bogus"}},
		{"unexpected argument", []string{"some-file"}},
		{"invalid base ref", []string{"--json", "--base", "does-not-exist"}},
		{"invalid base ref", []string{"--base=--all"}},
		{"invalid base ref", []string{"--base=HEAD:.gitignore"}},
	} {
		assertDiffFailure(t, tc.diagnostic, tc.args...)
		if !slices.Contains(tc.args, "--json") {
			assertDiffFailure(t, tc.diagnostic, append([]string{"--short"}, tc.args...)...)
		}
	}
	testutil.WriteFile(t, st, ".git/index", "not a git index\n")
	assertDiffFailure(t, "index", "--json")
	assertDiffFailure(t, "index", "--json", "--staged")
	assertDiffFailure(t, "index", "--short", "--staged")
	if err := os.RemoveAll(filepath.Join(st.Root, ".spec")); err != nil {
		t.Fatal(err)
	}
	assertDiffFailure(t, "not in a spec-managed repository", "--json")
}

func TestSpecDiffIsDeterministicAndReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-based Git driver and fake agent")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, ".gitattributes", "*.go filter=custom diff=custom\n")
	testutil.WriteFile(t, st, "changed.go", "old version\n")
	commit("initial commit")
	dir := t.TempDir()
	invoked := filepath.Join(dir, "invoked")
	helper := filepath.Join(dir, "helper.sh")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\ntouch '"+invoked+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"filter.custom.clean", "filter.custom.process", "diff.custom.command", "diff.custom.textconv", "core.fsmonitor"} {
		testutil.Git(t, st, "config", key, helper)
	}
	testutil.Git(t, st, "config", "filter.custom.required", "true")
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh "+helper+"\n")
	testutil.WriteFile(t, st, "changed.go", "new version\n")
	testutil.WriteFile(t, st, "new.go", "new file\n")
	before := diffTreeSnapshot(t, st.Root)
	first := runDiff(t, "--json", "--patch")
	AssertDiffText(t, first, "+new version", "+new file")
	for _, args := range [][]string{{"--json", "--patch"}, {"--staged", "--patch"}, {"--base", "HEAD", "--patch"}} {
		if got := runDiff(t, args...); args[0] == "--json" && got != first {
			t.Fatal("identical selection produced different reports")
		}
	}
	if !reflect.DeepEqual(before, diffTreeSnapshot(t, st.Root)) {
		t.Fatal("spec diff altered repository or workflow contents")
	}
	if _, err := os.Stat(invoked); !os.IsNotExist(err) {
		t.Fatalf("spec diff invoked a Git driver/helper or agent: %v", err)
	}
}

func TestSpecDiffDoesNotFreshenSharedIndexOrObjects(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "empty", "")
	commit("initial split index test")
	testutil.Git(t, st, "update-index", "--split-index")
	indexBase, err := git.Out(st.Root, "rev-parse", "--shared-index-path")
	if err != nil || strings.TrimSpace(indexBase) == "" {
		t.Fatalf("failed to locate split-index base: %q %v", indexBase, err)
	}
	blob, err := git.Out(st.Root, "rev-parse", "HEAD:empty")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(blob)
	paths := []string{
		filepath.Join(st.Root, strings.TrimSpace(indexBase)),
		filepath.Join(st.Root, ".git", "index"),
		filepath.Join(st.Root, ".git", "objects", id[:2], id[2:]),
	}
	stamp := time.Unix(1700000000, 0)
	for _, p := range paths {
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteFile(t, st, "empty", "now nonempty\n")
	testutil.WriteFile(t, st, "new", "untracked\n")
	r := readDiffReport(t, "--patch")
	assertDiffPaths(t, r, "empty", "new")
	AssertDiffText(t, *r.Patch, "+now nonempty", "+untracked")
	for _, args := range [][]string{{"--staged"}, {"--base=HEAD"}} {
		if r := readDiffReport(t, args...); r.Summary.Total != 0 {
			t.Fatalf("unexpected staged/base change(s): %+v", r.Files)
		}
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(stamp) {
			t.Errorf("inspect touched %s (mtime: %s)", p, info.ModTime())
		}
	}
}

func TestSpecDiffMissingPromisorObjectDoesNotFetch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-based fake transport")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "app", "original blob\n")
	commit("initial commit")
	blob, err := git.Out(st.Root, "rev-parse", "HEAD:app")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(blob)
	if err := os.Remove(filepath.Join(st.Root, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, st, "app", "working tree change\n")
	dir := t.TempDir()
	invoked := filepath.Join(dir, "invoked")
	if err := os.WriteFile(filepath.Join(dir, "git-remote-spectest"), []byte("#!/bin/sh\ntouch '"+invoked+"'\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	testutil.Git(t, st, "config", "remote.origin.url", "spectest::unused")
	testutil.Git(t, st, "config", "remote.origin.promisor", "true")
	testutil.Git(t, st, "config", "remote.origin.partialclonefilter", "blob:none")
	assertDiffFailure(t, "could not collect the diff: git diff", "--json", "--patch")
	if _, err := os.Stat(invoked); !os.IsNotExist(err) {
		t.Fatalf("spec diff launched a transport to fetch the missing object: %v", err)
	}
}

func diffTreeSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	s := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			s[path] = "symlink:" + target
			return err
		}
		b, err := os.ReadFile(path)
		s[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
