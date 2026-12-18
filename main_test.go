package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmddoc"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// Every command shown in usage must dispatch — a documented command that
// isn't in commands prints "unknown command" (shipped once with push).
func TestEveryDocumentedCommandDispatches(t *testing.T) {
	special := map[string]bool{"version": true, "completion": true, "help": true, "__complete": true}
	for _, d := range cmddoc.CommandDocs {
		if _, ok := commands[d.Name]; !ok && !special[d.Name] {
			t.Errorf("documented command %q not in commands map", d.Name)
		}
	}
	for name := range commands {
		if name == "list" { // documented alias of ls
			continue
		}
		if _, ok := cmddoc.CommandDocByName[name]; !ok {
			t.Errorf("dispatched command %q has no help entry", name)
		}
	}
}

func TestBootstrapAndRoadmapAndGraph(t *testing.T) {
	st := repofixture.Setup(t)
	os.WriteFile(filepath.Join(st.Root, "go.mod"), []byte("module x\n"), 0o644)
	if err := cmdspec.CmdBootstrap(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if st.Get("PROJ-001") == nil {
		t.Fatal("bootstrap created no project spec")
	}
	if err := cmdreport.CmdRoadmap(io.Discard, io.Discard, filepath.Join(st.Root, "ROADMAP.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(st.Root, "ROADMAP.md")); err != nil {
		t.Fatal(err)
	}
	if err := cmdreport.CmdGraph(io.Discard, io.Discard, false); err != nil {
		t.Fatal(err)
	}
	if err := cmdreport.CmdGraph(io.Discard, io.Discard, true); err != nil {
		t.Fatal(err)
	}
	if err := cmdreport.CmdAnalyze(io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

// FEAT-035: ps = the in-flight queue alone; status stays the dashboard.
func TestStatusPs(t *testing.T) {
	st := repofixture.Setup(t)
	body := "# x\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n"
	st.Create("feature", "active", body, map[string][]string{"status": {"accepted"}})
	st.Create("feature", "shipped", body, map[string][]string{"status": {"implemented"}})
	// records settle at accepted — only pending ones are in flight
	adr := "# x\n\n## Context\n\nc\n\n## Decision\n\nd\n\n## Consequences\n\nq\n"
	st.Create("adr", "settled-decision", adr, map[string][]string{"status": {"accepted"}})
	st.Create("adr", "pending-decision", adr, map[string][]string{"status": {"proposed"}})
	st.Create("imported", "imported-doc", body, map[string][]string{"status": {"accepted"}})
	var buf bytes.Buffer
	if code := run([]string{"ps"}, &buf, io.Discard); code != 0 {
		t.Fatalf("spec ps: exit %d", code)
	}
	out := buf.String()
	if strings.Contains(out, "Specs:") || !strings.Contains(out, "In flight:") {
		t.Fatalf("ps should print the queue, not the dashboard:\n%s", out)
	}
	if !strings.Contains(out, "active") || strings.Contains(out, "shipped") {
		t.Fatalf("in-flight should list accepted, not implemented:\n%s", out)
	}
	if !strings.Contains(out, "pending-decision") {
		t.Fatalf("a proposed ADR is still in flight:\n%s", out)
	}
	if strings.Contains(out, "settled-decision") || strings.Contains(out, "imported-doc") {
		t.Fatalf("accepted records are settled, not in flight:\n%s", out)
	}
	// status itself stays queue-free
	buf.Reset()
	if code := run([]string{"status"}, &buf, io.Discard); code != 0 {
		t.Fatal(code)
	}
	if strings.Contains(buf.String(), "In flight") {
		t.Fatalf("status should not show in-flight:\n%s", buf.String())
	}
	// empty queue
	repofixture.Setup(t)
	buf.Reset()
	if code := run([]string{"ps"}, &buf, io.Discard); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(buf.String(), "In flight: none") {
		t.Fatalf("empty queue should print none:\n%s", buf.String())
	}
}
