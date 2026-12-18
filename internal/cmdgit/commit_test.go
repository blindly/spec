package cmdgit

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// FEAT-037: spec commit owns the Spec-Exempt attestation the hook needs.
func TestSpecCommit(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	// Unattested code changes stay staged and HEAD stays in place.
	before := testutil.LastCommitMsg(t, st)
	testutil.WriteFile(t, st, "foo.go", "package x\n")
	if err := CmdCommit(&out, &errs, []string{"-m", "feat: code only"}); err == nil || !strings.Contains(err.Error(), "commit blocked") {
		t.Fatalf("expected coverage refusal, got %v", err)
	}
	if got := testutil.LastCommitMsg(t, st); got != before {
		t.Fatalf("refused commit changed HEAD: %q", got)
	}
	if got := git.Must(st.Root, "diff", "--cached", "--name-only"); !strings.Contains(got, "foo.go") {
		t.Fatal("refused commit lost the staged change")
	}

	// uncovered + --exempt: trailer with the reason
	testutil.WriteFile(t, st, "bar.go", "package x\n")
	errs.Reset()
	if err := CmdCommit(&out, &errs, []string{"-m", "fix", "--exempt", "restores documented behavior"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(testutil.LastCommitMsg(t, st), "Spec-Exempt: restores documented behavior") {
		t.Fatalf("want exempt trailer:\n%s", testutil.LastCommitMsg(t, st))
	}

	// uncovered + auto message: chore: prefix attests — no trailer needed
	testutil.WriteFile(t, st, "baz.go", "package x\n")
	if err := CmdCommit(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); strings.Contains(m, "Spec-Exempt") || !strings.HasPrefix(m, "chore: update ") {
		t.Fatalf("want chore: summary, prefix is the attestation:\n%s", m)
	}

	// uncovered + non-feat: prefix: the prefix itself attests — no
	// trailer, no warning
	testutil.WriteFile(t, st, "qux.go", "package x\n")
	errs.Reset()
	if err := CmdCommit(&out, &errs, []string{"-m", "fix: panic on empty config"}); err != nil {
		t.Fatal(err)
	}
	if m := testutil.LastCommitMsg(t, st); strings.Contains(m, "Spec-Exempt") {
		t.Fatalf("fix: prefix attests without a trailer:\n%s", m)
	}
	if errs.String() != "" {
		t.Fatalf("fix: prefix should commit silently:\n%s", errs.String())
	}

	// covered commit: no trailer
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	testutil.WriteFile(t, st, "more.go", "package x\n")
	if err := CmdCommit(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(testutil.LastCommitMsg(t, st), "Spec-Exempt") {
		t.Fatal("spec-covered commit should not attest")
	}

	// clean tree → nothing to commit
	out.Reset()
	if err := CmdCommit(&out, io.Discard, nil); err != nil ||
		!strings.Contains(out.String(), "nothing to commit") {
		t.Fatalf("want nothing-to-commit: %v\n%s", err, out.String())
	}
}

// FEAT-095: a successful commit retires transient review reports without
// touching unrelated tmp content; the no-op path is not a lifecycle boundary.
func TestSpecCommitCleansReviewReports(t *testing.T) {
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	testutil.WriteFile(t, st, ".spec/tmp/REVIEW_FEAT-001.md", "review one\n")
	testutil.WriteFile(t, st, ".spec/tmp/REVIEW_FEAT-002.md", "review two\n")
	testutil.WriteFile(t, st, ".spec/tmp/.gitignore", "*\n")
	testutil.WriteFile(t, st, ".spec/tmp/OTHER.txt", "keep\n")
	testutil.WriteFile(t, st, ".spec/tmp/nested/REVIEW_NESTED.md", "keep nested\n")
	if err := os.Mkdir(filepath.Join(st.Root, ".spec", "tmp", "REVIEW_DIR.md"), 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer
	if err := CmdCommit(&out, &errs, []string{"-m", "chore: add spec"}); err != nil {
		t.Fatalf("commit: %v\n%s", err, errs.String())
	}
	if !strings.Contains(out.String(), "removed 2 review report(s) from .spec/tmp") {
		t.Fatalf("cleanup count missing from stdout:\n%s", out.String())
	}
	if !strings.Contains(errs.String(), "REVIEW_DIR.md: not a regular file") {
		t.Fatalf("directory cleanup warning missing:\n%s", errs.String())
	}
	for _, rel := range []string{".spec/tmp/REVIEW_FEAT-001.md", ".spec/tmp/REVIEW_FEAT-002.md"} {
		if _, err := os.Stat(filepath.Join(st.Root, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed: %v", rel, err)
		}
	}
	for _, rel := range []string{".spec/tmp/.gitignore", ".spec/tmp/OTHER.txt", ".spec/tmp/nested/REVIEW_NESTED.md", ".spec/tmp/REVIEW_DIR.md"} {
		if _, err := os.Stat(filepath.Join(st.Root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("%s should remain: %v", rel, err)
		}
	}

	testutil.WriteFile(t, st, ".spec/tmp/REVIEW_FEAT-003.md", "still pending\n")
	out.Reset()
	if err := CmdCommit(&out, io.Discard, nil); err != nil ||
		!strings.Contains(out.String(), "nothing to commit") {
		t.Fatalf("want nothing-to-commit: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "tmp", "REVIEW_FEAT-003.md")); err != nil {
		t.Fatal("nothing-to-commit removed a pending review report")
	}
}

// FEAT-095: reports remain available when commit never reaches the
// successful-commit boundary.
func TestSpecCommitReviewReportsSurviveFailure(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, ".spec/config.yml", "pre_commit: [git badcommand]\n")
	testutil.WriteFile(t, st, ".spec/tmp/REVIEW_FEAT-001.md", "pending\n")
	testutil.WriteFile(t, st, "foo.go", "package x\n")

	if err := CmdCommit(io.Discard, io.Discard, []string{"-m", "chore: x"}); err == nil {
		t.Fatal("failing pre_commit check should abort the commit")
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "tmp", "REVIEW_FEAT-001.md")); err != nil {
		t.Fatal("pre-commit failure removed a pending review report")
	}

	testutil.WriteFile(t, st, ".spec/config.yml", "")
	if err := CmdCommit(io.Discard, io.Discard, []string{"-m", "feat: uncovered behavior"}); err == nil ||
		!strings.Contains(err.Error(), "commit blocked") {
		t.Fatalf("expected coverage refusal, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "tmp", "REVIEW_FEAT-001.md")); err != nil {
		t.Fatal("coverage refusal removed a pending review report")
	}
}

// FEAT-095: cleanup is best-effort because the commit already exists; an
// unremovable report warns without changing the command result.
func TestSpecCommitReviewReportRemovalFailureIsWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix directory permissions do not prevent deletion on windows")
	}
	st := repofixture.Setup(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	testutil.WriteFile(t, st, ".spec/tmp/.gitignore", "*\n")
	testutil.WriteFile(t, st, ".spec/tmp/REVIEW_FEAT-001.md", "pending\n")
	tmp := filepath.Join(st.Root, ".spec", "tmp")
	if err := os.Chmod(tmp, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(tmp, 0o755)

	var errs bytes.Buffer
	if err := CmdCommit(io.Discard, &errs, []string{"-m", "chore: add spec"}); err != nil {
		t.Fatalf("cleanup failure must not fail a successful commit: %v\n%s", err, errs.String())
	}
	if !strings.Contains(errs.String(), "warning: review report cleanup: REVIEW_FEAT-001.md") {
		t.Fatalf("cleanup warning missing:\n%s", errs.String())
	}
	if _, err := os.Stat(filepath.Join(tmp, "REVIEW_FEAT-001.md")); err != nil {
		t.Fatal("unremovable report should remain in place")
	}
}

// FEAT-095: push_on_commit cleanup belongs to the commit boundary, so a
// later push failure does not preserve reports for the already-committed tree.
func TestSpecCommitCleansReviewReportsBeforeFailedPush(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.GitInit(t, st)
	testutil.WriteFile(t, st, ".spec/config.yml", "push_on_commit: true\n")
	testutil.WriteFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	testutil.WriteFile(t, st, ".spec/tmp/REVIEW_FEAT-001.md", "committed review\n")

	if err := CmdCommit(io.Discard, io.Discard, []string{"-m", "chore: add spec"}); err == nil {
		t.Fatal("push without an origin should fail")
	}
	if _, err := os.Stat(filepath.Join(st.Root, ".spec", "tmp", "REVIEW_FEAT-001.md")); !os.IsNotExist(err) {
		t.Fatalf("review report should be removed after commit despite push failure: %v", err)
	}
}
