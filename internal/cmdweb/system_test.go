package cmdweb

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestWebBoardSystemSplit(t *testing.T) {
	st, srv, _ := SetupWeb(t)
	adr := "# x\n\n## Context\n\nc\n\n## Decision\n\nd\n\n## Consequences\n\nq\n"
	st.Create("project", "the project", "# p\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: x\n", map[string][]string{"status": {"implemented"}})
	live := testutil.FeatureWithStatus(t, st, "live feature", "implemented")
	testutil.FeatureWithStatus(t, st, "wip feature", "accepted")
	st.Create("adr", "standing decision", adr, map[string][]string{"status": {"accepted"}})
	st.Create("adr", "open decision", adr, map[string][]string{"status": {"proposed"}})
	st.Create("imported", "style guide", "# g\n", map[string][]string{"status": {"accepted"}})
	st.Create("feature", "depends on live", "# d\n", map[string][]string{"status": {"implemented"}, "depends_on": {live}})
	testutil.FeatureWithStatus(t, st, "old feature", "deprecated")
	gone := testutil.FeatureWithStatus(t, st, "gone feature", "rejected")
	if err := cmdspec.CmdArchive(io.Discard, []string{gone}); err != nil {
		t.Fatal(err)
	}
	repofixture.NewIdea(t, st, "some idea", nil)

	board := testutil.WebGet(t, srv.URL+"/board")
	for _, want := range []string{"wip feature", "open decision"} {
		if !strings.Contains(board, want) {
			t.Fatalf("board missing work in progress %q:\n%s", want, board)
		}
	}
	// by link, not title: the project's title is also the nav badge
	for _, not := range []string{live, "PROJ-001", "ADR-001", "DOC-001", "IDEA-001"} {
		if strings.Contains(board, `href="/spec/`+not+`"`) {
			t.Fatalf("board should not show %q:\n%s", not, board)
		}
	}
	if !strings.Contains(board, "5 spec(s) in the system") {
		t.Fatalf("board should count system specs:\n%s", board)
	}

	sys := testutil.WebGet(t, srv.URL+"/system")
	for _, want := range []string{`href="/spec/PROJ-001"`, "live feature", "standing decision", "style guide", "depends on live"} {
		if !strings.Contains(sys, want) {
			t.Fatalf("system missing %q:\n%s", want, sys)
		}
	}
	for _, not := range []string{"wip feature", "open decision", "old feature", "gone feature", "some idea"} {
		if strings.Contains(sys, not) {
			t.Fatalf("system should not show %q:\n%s", not, sys)
		}
	}
	// grouped in order Project, Features, Decisions, Imported docs
	p, f, d, i := strings.Index(sys, "<h2>Project"), strings.Index(sys, "<h2>Features"), strings.Index(sys, "<h2>Decisions"), strings.Index(sys, "<h2>Imported docs")
	if p < 0 || f < 0 || d < 0 || i < 0 || !(p < f && f < d && d < i) {
		t.Fatalf("sections missing or out of order:\n%s", sys)
	}
	if !strings.Contains(sys, `<a href="/spec/`+live+`">`+live+`</a></td></tr>`) {
		t.Fatalf("depends_on not linked:\n%s", sys)
	}
	if !strings.Contains(sys, time.Now().Format("2006-01-02")) {
		t.Fatalf("last-changed date missing (mtime fallback outside git):\n%s", sys)
	}
}

func TestWebSystemEmptyAndNav(t *testing.T) {
	_, srv, _ := SetupWeb(t)
	page := testutil.WebGet(t, srv.URL+"/system")
	if !strings.Contains(page, "Nothing in the system yet") {
		t.Fatalf("empty system page:\n%s", page)
	}
	if !strings.Contains(page, `<a href="/">inbox</a><a href="/board">board</a><a href="/system">system</a><a href="/new">new spec</a>`) {
		t.Fatalf("nav order:\n%s", page)
	}
}
