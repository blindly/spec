package cmdweb

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestWebInbox(t *testing.T) {
	st, srv, token := SetupWeb(t)

	page := testutil.WebGet(t, srv.URL+"/")
	if !strings.Contains(page, "Inbox empty") || !strings.Contains(page, `action="/idea"`) {
		t.Fatalf("empty inbox page:\n%s", page)
	}
	// capture via the inbox box
	resp := testutil.PostForm(t, srv.URL+"/idea", url.Values{"token": {token}, "title": {"first thought"}})
	resp.Body.Close()
	if resp.StatusCode != 303 || st.Get("IDEA-001") == nil {
		t.Fatalf("capture failed: %d", resp.StatusCode)
	}
	repofixture.NewIdea(t, st, "second thought", map[string][]string{"suggested_type": {"adr"}, "suggested_reason": {"a choice"}})
	testutil.FeatureWithStatus(t, st, "board item", "accepted")

	page = testutil.WebGet(t, srv.URL+"/")
	if !strings.Contains(page, "first thought") || !strings.Contains(page, "second thought") ||
		!strings.Contains(page, `action="/promote/IDEA-001"`) || !strings.Contains(page, `action="/discard/IDEA-001"`) {
		t.Fatalf("inbox list missing rows/actions:\n%s", page)
	}
	if strings.Contains(page, "board item") {
		t.Fatal("specs must not appear in the inbox")
	}
	if strings.Index(page, "second thought") > strings.Index(page, "first thought") {
		t.Fatal("inbox should list newest first")
	}
	if !strings.Contains(page, `<span class="badge" title="a choice">adr</span>`) || !strings.Contains(page, "<option selected>adr</option>") {
		t.Fatalf("suggested type badge / preselect missing:\n%s", page)
	}
	board := testutil.WebGet(t, srv.URL+"/board")
	if !strings.Contains(board, "board item") || strings.Contains(board, "first thought") {
		t.Fatalf("board should show specs but never ideas:\n%s", board)
	}

	// discard hides by default, toggle shows
	resp = testutil.PostForm(t, srv.URL+"/discard/IDEA-001", url.Values{"token": {token}})
	resp.Body.Close()
	if st.Get("IDEA-001").Status() != "discarded" {
		t.Fatal("web discard failed")
	}
	page = testutil.WebGet(t, srv.URL+"/")
	if strings.Contains(page, "first thought") || !strings.Contains(page, "1 discarded") {
		t.Fatalf("discarded idea should be hidden behind a toggle:\n%s", page)
	}
	if page = testutil.WebGet(t, srv.URL+"/?all=1"); !strings.Contains(page, "first thought") || !strings.Contains(page, "hide discarded") {
		t.Fatalf("?all=1 should show discarded:\n%s", page)
	}

	// promote redirects to the new spec's edit page and deletes the idea
	resp = testutil.PostForm(t, srv.URL+"/promote/IDEA-002", url.Values{"token": {token}, "type": {"adr"}})
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/edit/ADR-001" || st.Get("IDEA-002") != nil {
		t.Fatalf("web promote: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// bad token rejected on every inbox write
	for _, p := range []string{"/idea", "/promote/IDEA-001", "/discard/IDEA-001"} {
		resp = testutil.PostForm(t, srv.URL+p, url.Values{"token": {"wrong"}, "title": {"x"}, "type": {"feature"}})
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Fatalf("%s with bad token: %d", p, resp.StatusCode)
		}
	}
}

// FEAT-013: the new spec form is for typed specs; ideas come from the inbox.
func TestWebNewFormTypedOnly(t *testing.T) {
	st, srv, token := SetupWeb(t)
	page := testutil.WebGet(t, srv.URL+"/new")
	if strings.Contains(page, `value="idea"`) || !strings.Contains(page, `<option value="feature" selected>feature</option>`) || !strings.Contains(page, `<a href="/">inbox</a> as an idea`) {
		t.Fatalf("form should offer project/feature/adr with feature selected and link the inbox:\n%s", page)
	}
	resp := testutil.PostForm(t, srv.URL+"/new", url.Values{"token": {token}, "type": {"idea"}, "title": {"sneaky"}})
	resp.Body.Close()
	if resp.StatusCode == 303 || st.Get("IDEA-001") != nil {
		t.Fatal("posting an idea to /new should be rejected")
	}
}

// FEAT-013: refined ideas appear on the board as a "ready" column.
func TestWebBoardReadyColumn(t *testing.T) {
	st, srv, token := SetupWeb(t)
	if page := testutil.WebGet(t, srv.URL+"/board"); strings.Contains(page, "<h2>ready") {
		t.Fatal("no ready column without refined ideas")
	}
	repofixture.NewIdea(t, st, "raw thought", nil)
	repofixture.NewIdea(t, st, "dead thought", map[string][]string{"status": {"discarded"}})
	repofixture.NewIdea(t, st, "ready thought", map[string][]string{"status": {"refined"}, "suggested_type": {"adr"}, "suggested_reason": {"a choice"}})
	testutil.FeatureWithStatus(t, st, "wip", "proposed")
	board := testutil.WebGet(t, srv.URL+"/board")
	ready, proposed := strings.Index(board, "<h2>ready <span class=\"count\">1</span>"), strings.Index(board, "<h2>proposed")
	if ready < 0 || proposed < 0 || ready > proposed {
		t.Fatalf("ready column should come first with one idea:\n%s", board)
	}
	if !strings.Contains(board, "ready thought") || strings.Contains(board, "raw thought") || strings.Contains(board, "dead thought") {
		t.Fatalf("only refined ideas belong on the board:\n%s", board)
	}
	if !strings.Contains(board, `action="/promote/IDEA-003"`) || !strings.Contains(board, "<option selected>adr</option>") || !strings.Contains(board, `title="a choice">adr</span>`) {
		t.Fatalf("ready card should have the suggested badge and a preselected promote form:\n%s", board)
	}
	resp := testutil.PostForm(t, srv.URL+"/promote/IDEA-003", url.Values{"token": {token}, "type": {"adr"}})
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/edit/ADR-001" {
		t.Fatalf("promote from the board: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	// only refined ideas left → still a board, not "no work in progress"
	os.Remove(st.Get("FEAT-001").Path)
	repofixture.NewIdea(t, st, "another ready", map[string][]string{"status": {"refined"}})
	if board := testutil.WebGet(t, srv.URL+"/board"); strings.Contains(board, "No work in progress") || !strings.Contains(board, "another ready") {
		t.Fatalf("refined ideas alone should still show the board:\n%s", board)
	}
}

func TestWebEditIdeaStatusDropdown(t *testing.T) {
	st, srv, token := SetupWeb(t)
	repofixture.NewIdea(t, st, "editable", nil)
	testutil.FeatureWithStatus(t, st, "feat", "draft")
	page := testutil.WebGet(t, srv.URL+"/edit/IDEA-001")
	if !strings.Contains(page, "<option selected>new</option>") || !strings.Contains(page, "<option>refined</option>") || strings.Contains(page, "<option>accepted</option>") {
		t.Fatalf("idea edit dropdown should list idea statuses:\n%s", page)
	}
	page = testutil.WebGet(t, srv.URL+"/edit/FEAT-001")
	if !strings.Contains(page, "<option>accepted</option>") || strings.Contains(page, "<option>refined</option>") {
		t.Fatalf("feature edit dropdown should list spec statuses:\n%s", page)
	}
	// saving an idea with an idea status works; with a spec status it doesn't
	resp := testutil.PostForm(t, srv.URL+"/edit/IDEA-001", url.Values{"token": {token}, "status": {"refined"}, "body": {"# editable\n\n## Notes\n\nmore\n"}})
	resp.Body.Close()
	if resp.StatusCode != 303 || st.Get("IDEA-001").Status() != "refined" {
		t.Fatalf("idea save: %d %s", resp.StatusCode, st.Get("IDEA-001").Status())
	}
	resp = testutil.PostForm(t, srv.URL+"/edit/IDEA-001", url.Values{"token": {token}, "status": {"accepted"}, "body": {"# x\n"}})
	resp.Body.Close()
	if st.Get("IDEA-001").Status() != "refined" {
		t.Fatal("spec status accepted on an idea")
	}
}
