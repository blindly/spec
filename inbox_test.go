package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestIdeaCreate(t *testing.T) {
	st := repofixture.Setup(t)
	if err := commands["idea"]([]string{"better", "search"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.Root, repo.SpecDir, "inbox", "IDEA-001-better-search.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("idea file not created: %v", err)
	}
	s := st.Get("IDEA-001")
	if s.Type() != "idea" || s.Status() != "new" || !strings.Contains(string(data), "## Notes") {
		t.Fatalf("bad idea: type=%s status=%s\n%s", s.Type(), s.Status(), data)
	}
	if err := cmdcheck.CmdValidate(io.Discard, io.Discard); err != nil {
		t.Fatalf("fresh idea should validate (no required sections): %v", err)
	}
}
