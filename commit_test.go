package main

import (
	"bytes"
	"io"
	"os/exec"
	"strings"
	"testing"
)

func lastCommitMsg(t *testing.T, st Store) string {
	t.Helper()
	b, err := exec.Command("git", "-C", st.Root, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// FEAT-037: spec commit owns the Spec-Exempt attestation the hook needs.
func TestSpecCommit(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	commit("baseline")
	var out, errs bytes.Buffer

	// Unattested code changes stay staged and HEAD stays in place.
	before := lastCommitMsg(t, st)
	writeFile(t, st, "foo.go", "package x\n")
	if err := cmdCommit(&out, &errs, []string{"-m", "feat: code only"}); err == nil || !strings.Contains(err.Error(), "commit blocked") {
		t.Fatalf("expected coverage refusal, got %v", err)
	}
	if got := lastCommitMsg(t, st); got != before {
		t.Fatalf("refused commit changed HEAD: %q", got)
	}
	if got := mustGit(st.Root, "diff", "--cached", "--name-only"); !strings.Contains(got, "foo.go") {
		t.Fatal("refused commit lost the staged change")
	}

	// uncovered + --exempt: trailer with the reason
	writeFile(t, st, "bar.go", "package x\n")
	errs.Reset()
	if err := cmdCommit(&out, &errs, []string{"-m", "fix", "--exempt", "restores documented behavior"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lastCommitMsg(t, st), "Spec-Exempt: restores documented behavior") {
		t.Fatalf("want exempt trailer:\n%s", lastCommitMsg(t, st))
	}

	// uncovered + auto message: chore: prefix attests — no trailer needed
	writeFile(t, st, "baz.go", "package x\n")
	if err := cmdCommit(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); strings.Contains(m, "Spec-Exempt") || !strings.HasPrefix(m, "chore: update ") {
		t.Fatalf("want chore: summary, prefix is the attestation:\n%s", m)
	}

	// uncovered + non-feat: prefix: the prefix itself attests — no
	// trailer, no warning
	writeFile(t, st, "qux.go", "package x\n")
	errs.Reset()
	if err := cmdCommit(&out, &errs, []string{"-m", "fix: panic on empty config"}); err != nil {
		t.Fatal(err)
	}
	if m := lastCommitMsg(t, st); strings.Contains(m, "Spec-Exempt") {
		t.Fatalf("fix: prefix attests without a trailer:\n%s", m)
	}
	if errs.String() != "" {
		t.Fatalf("fix: prefix should commit silently:\n%s", errs.String())
	}

	// covered commit: no trailer
	writeFile(t, st, "specs/features/FEAT-009-x.md",
		"---\nid: FEAT-009\ntype: feature\nstatus: draft\n---\n# x\n")
	writeFile(t, st, "more.go", "package x\n")
	if err := cmdCommit(&out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lastCommitMsg(t, st), "Spec-Exempt") {
		t.Fatal("spec-covered commit should not attest")
	}

	// clean tree → nothing to commit
	out.Reset()
	if err := cmdCommit(&out, io.Discard, nil); err != nil ||
		!strings.Contains(out.String(), "nothing to commit") {
		t.Fatalf("want nothing-to-commit: %v\n%s", err, out.String())
	}
}
