package cmdweb

import (
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestWebArchive(t *testing.T) {
	st, srv, _ := SetupWeb(t)
	gone := testutil.FeatureWithStatus(t, st, "gone feature", "rejected")
	testutil.FeatureWithStatus(t, st, "live feature", "accepted")
	repofixture.NewIdea(t, st, "gone idea", map[string][]string{"status": {"discarded"}})
	if err := cmdspec.CmdArchive(io.Discard, []string{gone, "IDEA-001"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/board", "/board?all=1"} {
		page := testutil.WebGet(t, srv.URL+p)
		if strings.Contains(page, "gone feature") || !strings.Contains(page, "live feature") {
			t.Fatalf("%s should exclude archived specs:\n%s", p, page)
		}
		if !strings.Contains(page, `2 archived — <a href="/archive">view archive</a>`) {
			t.Fatalf("%s missing archive link:\n%s", p, page)
		}
	}
	if page := testutil.WebGet(t, srv.URL+"/?all=1"); strings.Contains(page, "gone idea") {
		t.Fatal("inbox should exclude archived ideas, even with ?all=1")
	}
	page := testutil.WebGet(t, srv.URL+"/archive")
	if !strings.Contains(page, `href="/spec/`+gone+`"`) || !strings.Contains(page, "gone idea") || strings.Contains(page, "live feature") {
		t.Fatalf("archive page:\n%s", page)
	}
	if page := testutil.WebGet(t, srv.URL+"/spec/"+gone); !strings.Contains(page, `<a href="/archive">archived</a>`) {
		t.Fatalf("archived spec page should be reachable and marked:\n%s", page)
	}
}
