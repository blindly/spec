package cmdweb

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestDeferredBoardVisibleByDefault(t *testing.T) {
	st := testutil.SetupFiles(t)
	accepted := testutil.FeatureWithStatus(t, st, "Parked feature", "accepted")
	idea := repofixture.NewIdea(t, st, "Parked idea", map[string][]string{"status": {repo.IdeaRefined}})
	for _, id := range []string{accepted, idea.ID()} {
		if err := cmdspec.CmdDefer(io.Discard, []string{id}); err != nil {

			t.Fatal(err)
		}
	}
	h := testWebHandler(st, config.LoadConfig(st.Root), "token")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/board", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/board returned %d", w.Code)
	}
	_, column, ok := strings.Cut(w.Body.String(), "<h2>Deferred ")
	if !ok || !strings.Contains(column, `href="/spec/`+accepted+`"`) ||
		!strings.Contains(column, `href="/spec/`+idea.ID()+`"`) ||
		strings.Contains(w.Body.String(), "<h2>ready ") || strings.Contains(w.Body.String(), "<h2>accepted ") {
		t.Errorf("board should group parked entries without advertising readiness:\n%s", w.Body.String())
	}
}
