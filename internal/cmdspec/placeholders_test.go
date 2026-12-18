package cmdspec

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestPlaceholderDetectionMatrix(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int // number of findings; 0 means clean
	}{
		{"bare marker", testutil.BodyWith("## Motivation", "", "TODO"), 1},
		{"hint line", testutil.BodyWith("## Overview", "", "TODO: Describe the project."), 1},
		{"checkbox item", testutil.BodyWith("## Acceptance Criteria", "", "- [ ] TODO"), 1},
		{"checked item", testutil.BodyWith("## Acceptance Criteria", "", "- [x] TODO"), 1},
		{"plain bullet", testutil.BodyWith("## Goals", "", "- TODO"), 1},
		{"numbered item", testutil.BodyWith("## Plan", "", "1. TODO"), 1},
		{"addresses stub", testutil.BodyWith("## Requirements", "", "Addresses: TODO (list REQ-xxx ids this feature implements)"), 1},
		{"unexpanded title", "# {{.Title}}\n\n## Summary\n\nreal\n", 1},
		{"fenced example skipped", testutil.BodyWith("## Design", "", "```markdown", "TODO: what needs doing and why.", "1. TODO", "- [x] TODO", "```"), 0},
		{"tilde fence skipped", testutil.BodyWith("## Design", "", "~~~", "TODO", "~~~"), 0},
		{"indented fence skipped", testutil.BodyWith("## Design", "", "  ```", "  TODO: hint", "  ```"), 0},
		{"prose mention", testutil.BodyWith("## Design", "", "The TODO comments in code are tracked separately."), 0},
		{"plural word", testutil.BodyWith("## Design", "", "TODOs are not allowed here."), 0},
		{"lowercase", testutil.BodyWith("## Design", "", "todo: lowercase is prose"), 0},
		{"real criterion", testutil.BodyWith("## Acceptance Criteria", "", "- [ ] Implement the thing"), 0},
		{"mid-line mention", testutil.BodyWith("## Design", "", "Use a TODO marker when drafting."), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cmdcheck.UnresolvedPlaceholders(tc.body)
			if len(got) != tc.want {
				t.Fatalf("want %d findings, got %d: %+v", tc.want, len(got), got)
			}
		})
	}
}

func TestPlaceholderSectionAndLine(t *testing.T) {
	body := "# t\n\n## Summary\n\nreal\n\n## Motivation\n\nmore\n\nTODO\n\n## Design\n\nTODO: hint\n"
	got := cmdcheck.UnresolvedPlaceholders(body)
	if len(got) != 2 {
		t.Fatalf("want 2 findings, got %+v", got)
	}
	if got[0].Section != "Motivation" || got[0].Line != 11 || got[0].Text != "TODO" {
		t.Errorf("first finding wrong: %+v", got[0])
	}
	if got[1].Section != "Design" || got[1].Line != 15 {
		t.Errorf("second finding wrong: %+v", got[1])
	}
}

func TestCheckWarnsButPasses(t *testing.T) {
	st := repofixture.Setup(t)
	id := testutil.FeatureWithStatus(t, st, "unfinished", "proposed")
	testutil.WriteBody(t, st, id, "# unfinished\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	draft := testutil.FeatureWithStatus(t, st, "draft is fine", "draft")
	testutil.WriteBody(t, st, draft, "# draft\n\n## Summary\n\nTODO\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: TODO\n\n## Design\n\nTODO\n\n## Acceptance Criteria\n\n- [ ] TODO\n")

	var out bytes.Buffer
	if err := cmdcheck.CmdCheck(&out, io.Discard); err != nil {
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
	st := testutil.SetupFiles(t)
	bad := testutil.FeatureWithStatus(t, st, "half formed", "proposed")
	testutil.WriteBody(t, st, bad, "# half\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	good := testutil.FeatureWithStatus(t, st, "well formed", "proposed")

	var out bytes.Buffer
	err := CmdAccept(&out, io.Discard, []string{bad, good})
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
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	id := testutil.FeatureWithStatus(t, st, "half formed", "proposed")
	testutil.WriteBody(t, st, id, "# half\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")

	if _, err := runApply([]string{id}, ApplyOpts{Print: true}, ""); err == nil ||
		!strings.Contains(err.Error(), "unresolved template placeholder") {
		t.Fatalf("apply should refuse placeholders: %v", err)
	}
	if _, err := runApply([]string{id}, ApplyOpts{Print: true, Force: true}, ""); err != nil {
		t.Fatalf("--force should override: %v", err)
	}
}

func TestImplicitApplySkipsPlaceholders(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.FakeApplyAgent(t, st, "")
	bad := testutil.FeatureWithStatus(t, st, "stale accepted", "accepted")
	testutil.WriteBody(t, st, bad, "# half\n\n## Summary\n\nreal\n\n## Motivation\n\nTODO\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n")
	good := testutil.FeatureWithStatus(t, st, "clean", "accepted")
	t.Setenv("FAKE_IMPLEMENT", good)
	testutil.SetTerminal(t, false)

	out, err := runApply(nil, ApplyOpts{Yes: true}, "")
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
