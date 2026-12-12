package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeImportedSource(t *testing.T, st Store, name, content string) string {
	t.Helper()
	p := filepath.Join(st.Root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportRecordsRelativeSourceAndHashes(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "docs/guide.md", "# Guide\n\nbody\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"docs/guide.md"}); err != nil {
		t.Fatal(err)
	}
	s := st.Get("DOC-001")
	if s == nil {
		t.Fatal("import failed")
	}
	if got := metaGet(s.Meta, metaSource, ""); got != "docs/guide.md" {
		t.Fatalf("source = %q, want repo-relative docs/guide.md", got)
	}
	if metaGet(s.Meta, metaSourceHash, "") == "" || metaGet(s.Meta, metaImportedBodyHash, "") == "" {
		t.Fatalf("hashes not recorded: %+v", s.Meta)
	}
	if !isTrackedImport(*s) || isFrozenImport(*s) {
		t.Fatalf("import should be tracked and not frozen: %+v", s.Meta)
	}
}

func TestImportSnapshotFreezes(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "snap.md", "# Snap\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"--snapshot", "snap.md"}); err != nil {
		t.Fatal(err)
	}
	s := st.Get("DOC-001")
	if !isFrozenImport(*s) {
		t.Fatalf("--snapshot should freeze: %+v", s.Meta)
	}
}

func TestImportedFreshnessStates(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "a.md", "# A\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if got := evaluateImport(st, *st.Get("DOC-001")).State; got != importedFresh {
		t.Fatalf("state = %s, want fresh", got)
	}
	writeImportedSource(t, st, "a.md", "# A\nchanged\n")
	if got := evaluateImport(st, *st.Get("DOC-001")).State; got != importedStale {
		t.Fatalf("state = %s, want stale", got)
	}
	warns := importedCheckWarnings(st)
	if len(warns) != 1 || !strings.Contains(warns[0], "changed") {
		t.Fatalf("warnings = %v", warns)
	}
	os.Remove(filepath.Join(st.Root, "a.md"))
	if got := evaluateImport(st, *st.Get("DOC-001")).State; got != importedMissing {
		t.Fatalf("state = %s, want missing", got)
	}
}

func TestImportedUntrackedIsSilent(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "legacy.md", "# L\n")
	if _, err := st.Create("imported", "legacy", "# L\n", map[string][]string{
		metaSource: {"legacy.md"},
	}); err != nil {
		t.Fatal(err)
	}
	writeImportedSource(t, st, "legacy.md", "changed\n")
	if warns := importedCheckWarnings(st); len(warns) != 0 {
		t.Fatalf("untracked import should be silent, got %v", warns)
	}
}

func TestImportedFreezeAndUnfreeze(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "a.md", "# A\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	writeImportedSource(t, st, "a.md", "changed\n")
	if err := cmdImported(os.Stdout, os.Stderr, []string{"freeze", "DOC-001"}); err != nil {
		t.Fatal(err)
	}
	if warns := importedCheckWarnings(st); len(warns) != 0 {
		t.Fatalf("frozen import should be silent, got %v", warns)
	}
	if got := evaluateImport(st, *st.Get("DOC-001")).State; got != importedFrozen {
		t.Fatalf("state = %s, want frozen", got)
	}
	if err := cmdImported(os.Stdout, os.Stderr, []string{"unfreeze", "DOC-001"}); err != nil {
		t.Fatal(err)
	}
	if warns := importedCheckWarnings(st); len(warns) != 1 {
		t.Fatalf("unfrozen stale import should warn, got %v", warns)
	}
}

func TestImportedRefresh(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "a.md", "# A\n\nold\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	writeImportedSource(t, st, "a.md", "# A\n\nnew\n")
	if err := cmdImported(os.Stdout, os.Stderr, []string{"refresh", "DOC-001"}); err != nil {
		t.Fatal(err)
	}
	s := st.Get("DOC-001")
	if !strings.Contains(s.Body, "new") || strings.Contains(s.Body, "old") {
		t.Fatalf("body not refreshed: %q", s.Body)
	}
	if got := evaluateImport(st, *s).State; got != importedFresh {
		t.Fatalf("state = %s, want fresh after refresh", got)
	}
	if s.ID() != "DOC-001" || s.Type() != "imported" {
		t.Fatalf("identity not preserved: %+v", s.Meta)
	}
}

func TestImportedRefreshProtectsLocalEdits(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "a.md", "# A\n\nbody\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	s := st.Get("DOC-001")
	meta := copyMeta(s.Meta)
	edited := strings.Replace(s.Body, "body", "locally edited", 1)
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, edited)), 0o644); err != nil {
		t.Fatal(err)
	}
	writeImportedSource(t, st, "a.md", "# A\n\nsource changed\n")
	if err := cmdImported(os.Stdout, os.Stderr, []string{"refresh", "DOC-001"}); err == nil {
		t.Fatal("refresh should refuse local edits")
	}
	if err := cmdImported(os.Stdout, os.Stderr, []string{"refresh", "--force", "DOC-001"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.Get("DOC-001").Body, "source changed") {
		t.Fatal("forced refresh did not replace body")
	}
}

func TestImportedRefreshMissingSourceLeavesSpec(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "a.md", "# A\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(st.Get("DOC-001").Path)
	os.Remove(filepath.Join(st.Root, "a.md"))
	if err := cmdImported(os.Stdout, os.Stderr, []string{"refresh", "DOC-001"}); err == nil {
		t.Fatal("refresh should fail when source is missing")
	}
	after, _ := os.ReadFile(st.Get("DOC-001").Path)
	if !bytes.Equal(before, after) {
		t.Fatal("failed refresh modified the spec")
	}
}

func TestImportedCheckJSONAndExit(t *testing.T) {
	st := setupRepo(t)
	writeImportedSource(t, st, "a.md", "# A\n")
	if err := cmdImport(os.Stdout, os.Stderr, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdImported(&out, os.Stderr, []string{"check", "--json"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"state": "fresh"`) || !strings.Contains(out.String(), `"imports": [`) {
		t.Fatalf("unexpected JSON: %s", out.String())
	}
	writeImportedSource(t, st, "a.md", "changed\n")
	out.Reset()
	if err := cmdImported(&out, os.Stderr, []string{"check"}); err == nil {
		t.Fatal("check should exit nonzero on stale")
	}
}
