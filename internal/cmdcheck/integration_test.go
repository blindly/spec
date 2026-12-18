package cmdcheck_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestValidateCatchesMissingSection(t *testing.T) {
	testutil.SetupFiles(t)
	if err := cmdspec.CmdNew(io.Discard, io.Discard, "feature", "broken"); err != nil {
		t.Fatal(err)
	}
	st, _ := repo.MustStore()
	s := st.Get("FEAT-001")
	if err := os.WriteFile(s.Path, []byte("---\nid: FEAT-001\ntype: feature\n---\n# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cmdcheck.CmdValidate(io.Discard, io.Discard); err == nil {
		t.Fatal("expected validation failure")
	}
}

func TestValidateOK(t *testing.T) {
	testutil.SetupFiles(t)
	cmdspec.CmdNew(io.Discard, io.Discard, "project", "p")
	cmdspec.CmdNew(io.Discard, io.Discard, "feature", "f")
	if err := cmdcheck.CmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestImportAndExport(t *testing.T) {
	st := testutil.SetupFiles(t)
	src := filepath.Join(st.Root, "notes.md")
	os.WriteFile(src, []byte("# Notes\n\nhello\n"), 0o644)
	if err := cmdcheck.CmdImport(io.Discard, io.Discard, []string{src}); err != nil {
		t.Fatal(err)
	}
	if st.Get("DOC-001") == nil {
		t.Fatal("import failed")
	}
	out := filepath.Join(st.Root, "meta.json")
	if err := cmdreport.CmdExport(io.Discard, io.Discard, out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	if !strings.Contains(string(data), "DOC-001") {
		t.Fatal("export missing spec")
	}
}
