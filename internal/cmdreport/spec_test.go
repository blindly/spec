package cmdreport

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestSearchAndTrace(t *testing.T) {
	st := testutil.SetupFiles(t)
	body := "# p\n\n## Overview\n\nx\n\n## Requirements\n\n- REQ-001: login support\n"
	if _, err := st.Create("project", "p", body, nil); err != nil {
		t.Fatal(err)
	}
	if err := CmdSearch(io.Discard, io.Discard, "login support"); err != nil {
		t.Fatal(err)
	}
	if err := cmdspec.CmdDraftFeature(io.Discard, io.Discard, "add login page"); err != nil {
		t.Fatal(err)
	}
	feat := st.Get("FEAT-001")
	if feat == nil || !strings.Contains(feat.Body, "REQ-001") {
		t.Fatalf("draft should link REQ-001: %+v", feat)
	}
	if err := CmdTrace(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestList(t *testing.T) {
	st := testutil.SetupFiles(t)
	if _, err := st.Create("feature", "Alpha", "# Alpha\n", nil); err != nil {
		t.Fatal(err)
	}
	arch, err := st.Create("adr", "Old decision", "# Old\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	arch.Meta["status"] = []string{"deprecated"}
	if _, err := st.Archive(arch); err != nil {
		t.Fatal(err)
	}
	repofixture.NewIdea(t, st, "loose thought", nil)
	var buf bytes.Buffer
	if err := CmdList(&buf, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "FEAT-001") || !strings.Contains(out, "Alpha") ||
		!strings.Contains(out, "specs/features/FEAT-001-alpha.md") {
		t.Fatalf("listing missing spec or path:\n%s", out)
	}
	if strings.Contains(out, "IDEA-") {
		t.Fatalf("ideas listed by spec ls (they belong to spec inbox):\n%s", out)
	}
	if strings.Contains(out, "ADR-001") {
		t.Fatalf("archived spec listed by default:\n%s", out)
	}
	buf.Reset()
	if err := CmdList(&buf, io.Discard, []string{"--all"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "ADR-001") || !strings.Contains(buf.String(), "(archived)") {
		t.Fatalf("--all did not list archived spec:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "IDEA-") {
		t.Fatalf("ideas listed by spec ls --all:\n%s", buf.String())
	}
	buf.Reset()
	if err := CmdList(&buf, io.Discard, []string{"--paths"}); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(buf.String())
	if got != "specs/features/FEAT-001-alpha.md" {
		t.Fatalf("--paths output: %q", got)
	}
}

func TestStatusGroupsFinished(t *testing.T) {
	st := testutil.SetupFiles(t)
	body := "# x\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
	st.Create("feature", "a", body, map[string][]string{"status": {"implemented"}})
	st.Create("feature", "b", body, map[string][]string{"status": {"accepted"}})
	st.Create("feature", "c", body, map[string][]string{"status": {"deprecated"}})
	var buf bytes.Buffer
	if err := CmdStatus(&buf, io.Discard); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	// implemented is live (ADR-003): listed with active work, before "finished"
	acc, impl, fin, dep := strings.Index(out, "accepted"), strings.Index(out, "implemented"), strings.Index(out, "finished:"), strings.Index(out, "deprecated")
	if acc < 0 || impl < 0 || fin < 0 || dep < 0 || !(acc < fin && impl < fin && fin < dep) {
		t.Fatalf("accepted and implemented should precede the finished group (deprecated):\n%s", out)
	}
}
