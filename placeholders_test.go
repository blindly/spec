package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func bodyWith(lines ...string) string {
	return "# t\n\n" + strings.Join(lines, "\n") + "\n"
}

func TestPlaceholderDetectionMatrix(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int // number of findings; 0 means clean
	}{
		{"bare marker", bodyWith("## Motivation", "", "TODO"), 1},
		{"hint line", bodyWith("## Overview", "", "TODO: Describe the project."), 1},
		{"checkbox item", bodyWith("## Acceptance Criteria", "", "- [ ] TODO"), 1},
		{"checked item", bodyWith("## Acceptance Criteria", "", "- [x] TODO"), 1},
		{"plain bullet", bodyWith("## Goals", "", "- TODO"), 1},
		{"numbered item", bodyWith("## Plan", "", "1. TODO"), 1},
		{"addresses stub", bodyWith("## Requirements", "", "Addresses: TODO (list REQ-xxx ids this feature implements)"), 1},
		{"unexpanded title", "# {{.Title}}\n\n## Summary\n\nreal\n", 1},
		{"fenced example skipped", bodyWith("## Design", "", "```markdown", "TODO: what needs doing and why.", "1. TODO", "- [x] TODO", "```"), 0},
		{"tilde fence skipped", bodyWith("## Design", "", "~~~", "TODO", "~~~"), 0},
		{"indented fence skipped", bodyWith("## Design", "", "  ```", "  TODO: hint", "  ```"), 0},
		{"prose mention", bodyWith("## Design", "", "The TODO comments in code are tracked separately."), 0},
		{"plural word", bodyWith("## Design", "", "TODOs are not allowed here."), 0},
		{"lowercase", bodyWith("## Design", "", "todo: lowercase is prose"), 0},
		{"real criterion", bodyWith("## Acceptance Criteria", "", "- [ ] Implement the thing"), 0},
		{"mid-line mention", bodyWith("## Design", "", "Use a TODO marker when drafting."), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := unresolvedPlaceholders(tc.body)
			if len(got) != tc.want {
				t.Fatalf("want %d findings, got %d: %+v", tc.want, len(got), got)
			}
		})
	}
}

func TestPlaceholderSectionAndLine(t *testing.T) {
	body := "# t\n\n## Summary\n\nreal\n\n## Motivation\n\nmore\n\nTODO\n\n## Design\n\nTODO: hint\n"
	got := unresolvedPlaceholders(body)
	if len(got) != 2 {
		t.Fatalf("want 2 findings, got %+v", got)
	}
	if got[0].section != "Motivation" || got[0].line != 11 || got[0].text != "TODO" {
		t.Errorf("first finding wrong: %+v", got[0])
	}
	if got[1].section != "Design" || got[1].line != 15 {
		t.Errorf("second finding wrong: %+v", got[1])
	}
}

func writeBody(t *testing.T, st Store, id, body string) {
	t.Helper()
	s := st.Get(id)
	if s == nil {
		t.Fatalf("no spec %s", id)
	}
	s.Body = body
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(s.Meta, body)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckWarnsButPasses(t *testing.T) {
	st := setupRepo(t)
	id := featureWithStatus(t, st, "unfinished", "proposed")
	writeBody(t, st, id, "# unfinished\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	draft := featureWithStatus(t, st, "draft is fine", "draft")
	writeBody(t, st, draft, "# draft\n\n## Summary\n\nTODO\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: TODO\n\n## Design\n\nTODO\n\n## Acceptance Criteria\n\n- [ ] TODO\n")

	var out bytes.Buffer
	if err := cmdCheck(&out, io.Discard); err != nil {
		t.Fatalf("check should pass with warnings: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "WARN  "+id+": unresolved template placeholder in Motivation") {
		t.Fatalf("check missing placeholder warning:\n%s", out.String())
	}
	if strings.Contains(out.String(), "WARN  "+draft) {
		t.Fatalf("draft spec should not be flagged:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "OK  check passed") {
		t.Fatalf("check should still pass:\n%s", out.String())
	}
}

func TestAcceptRefusesPlaceholders(t *testing.T) {
	st := setupRepo(t)
	bad := featureWithStatus(t, st, "half formed", "proposed")
	writeBody(t, st, bad, "# half\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	good := featureWithStatus(t, st, "well formed", "proposed")

	var out bytes.Buffer
	err := cmdAccept(&out, io.Discard, []string{bad, good})
	if err == nil {
		t.Fatal("accept should fail when one spec has placeholders")
	}
	if !strings.Contains(out.String(), bad+": unresolved template placeholder") {
		t.Fatalf("accept output should list findings:\n%s", out.String())
	}
	if got := st.Get(bad).Status(); got != "proposed" {
		t.Fatalf("bad spec status changed to %s", got)
	}
	if got := st.Get(good).Status(); got != "accepted" {
		t.Fatalf("good spec should still be accepted, got %s", got)
	}
}

func TestApplyRefusesPlaceholdersUnlessForced(t *testing.T) {
	st := setupRepo(t)
	fakeApplyAgent(t, st, "")
	id := featureWithStatus(t, st, "half formed", "proposed")
	writeBody(t, st, id, "# half\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")

	if _, err := runApply([]string{id}, applyOpts{Print: true}, ""); err == nil ||
		!strings.Contains(err.Error(), "unresolved template placeholder") {
		t.Fatalf("apply should refuse placeholders: %v", err)
	}
	if _, err := runApply([]string{id}, applyOpts{Print: true, Force: true}, ""); err != nil {
		t.Fatalf("--force should override: %v", err)
	}
}

func TestImplicitApplySkipsPlaceholders(t *testing.T) {
	st := setupRepo(t)
	fakeApplyAgent(t, st, "")
	bad := featureWithStatus(t, st, "stale accepted", "accepted")
	writeBody(t, st, bad, "# half\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	good := featureWithStatus(t, st, "clean", "accepted")
	t.Setenv("FAKE_IMPLEMENT", good)
	setTerminal(t, false)

	out, err := runApply(nil, applyOpts{Yes: true}, "")
	if err != nil {
		t.Fatalf("implicit apply should proceed without the bad spec: %v\n%s", err, out)
	}
	if !strings.Contains(out, "skipping "+bad) || strings.Contains(out, "Applying "+bad) {
		t.Fatalf("bad spec should be skipped with a warning:\n%s", out)
	}
	if !strings.Contains(out, "Applying "+good) {
		t.Fatalf("good spec should still apply:\n%s", out)
	}
}
