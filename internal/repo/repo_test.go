package repo_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestExtractTypeSuggestion(t *testing.T) {
	out := "# Spec\n\nbody\n\nSPEC-TYPE-SUGGESTION: adr: records a decision between two options\n"
	rest, typ, reason := repo.ExtractTypeSuggestion(out, "feature")
	if typ != "adr" || reason != "records a decision between two options" || strings.Contains(rest, "SPEC-TYPE") {
		t.Fatalf("got %q %q rest=%q", typ, reason, rest)
	}
	// same type, unknown type, or no marker → no suggestion, marker still stripped
	for _, in := range []string{
		"# S\n\nSPEC-TYPE-SUGGESTION: feature: fits\n",
		"# S\n\nSPEC-TYPE-SUGGESTION: bug: nope\n",
		"# S\n\nbody\n",
	} {
		rest, typ, _ := repo.ExtractTypeSuggestion(in, "feature")
		if typ != "" || strings.Contains(rest, "SPEC-TYPE") {
			t.Fatalf("%q: got %q rest=%q", in, typ, rest)
		}
	}
}

func TestFacts(t *testing.T) {
	st := testutil.SetupFiles(t)
	// list on empty file
	var buf bytes.Buffer
	if err := repo.CmdFact(&buf, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No facts") {
		t.Fatalf("expected empty facts notice, got %q", buf.String())
	}
	// set + get
	if err := repo.CmdFact(io.Discard, io.Discard, []string{"set", "domain", "exemplo.pt"}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := repo.CmdFact(&buf, io.Discard, []string{"get", "domain"}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(buf.String()) != "exemplo.pt" {
		t.Fatalf("get: %q", buf.String())
	}
	// overwrite preserves file
	if err := repo.CmdFact(io.Discard, io.Discard, []string{"set", "domain", "novo.pt"}); err != nil {
		t.Fatal(err)
	}
	if v := repo.FactsMap(repo.LoadFacts(st.Root))["domain"]; v != "novo.pt" {
		t.Fatalf("set overwrite: %q", v)
	}
	// substitution at create time
	if _, err := st.Create("feature", "sub test", "# t\n\n## Summary\n\nDomain: {fact:domain}\n", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.Get("FEAT-001").Body, "Domain: novo.pt") {
		t.Fatalf("substitution failed: %q", st.Get("FEAT-001").Body)
	}
	// check: undefined reference fails
	st.Create("feature", "bad ref", "# t\n\n## Summary\n\n{fact:missing}\n", nil)
	buf.Reset()
	if err := cmdcheck.CmdCheck(&buf, io.Discard); err == nil {
		t.Fatal("check should fail on undefined fact reference")
	}
	if !strings.Contains(buf.String(), "{fact:missing}") {
		t.Fatalf("check output: %q", buf.String())
	}
	// unset
	if err := repo.CmdFact(io.Discard, io.Discard, []string{"unset", "domain"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := repo.FactsMap(repo.LoadFacts(st.Root))["domain"]; ok {
		t.Fatal("unset failed")
	}
	if err := repo.CmdFact(io.Discard, io.Discard, []string{"unset", "domain"}); err == nil {
		t.Fatal("unset of missing key should error")
	}
}
