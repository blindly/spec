package cmdweb

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

// newTestServer serves st's web UI and returns its base URL.
func newTestServer(t *testing.T, st spec.Store) string {
	t.Helper()
	srv := httptest.NewServer(testWebHandler(st, config.LoadConfig(st.Root), "t"))
	t.Cleanup(srv.Close)
	return srv.URL
}

// The web server caches git state between requests; it must still notice
// new commits and uncommitted edits.
func TestWebGitCacheInvalidates(t *testing.T) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "cached", "app.go")
	testutil.WriteFile(t, st, "app.go", "1")
	commit("init")
	srv := newTestServer(t, st)
	badge := `may be stale</span>`
	if strings.Contains(testutil.WebGet(t, srv+"/system"), badge) {
		t.Fatal("no drift yet")
	}
	testutil.WriteFile(t, st, "app.go", "2") // uncommitted change to a covered file
	if !strings.Contains(testutil.WebGet(t, srv+"/system"), badge) {
		t.Fatal("cache didn't notice an uncommitted edit")
	}
	os.WriteFile(st.Get(s.ID()).Path, []byte(spec.DumpFrontmatter(s.Meta, s.Body+"\nupdated\n")), 0o644)
	commit("update spec and code")
	if strings.Contains(testutil.WebGet(t, srv+"/system"), badge) {
		t.Fatal("cache didn't notice a new commit")
	}
	testutil.WriteFile(t, st, "app.go", "3")
	commit("code only")
	if !strings.Contains(testutil.WebGet(t, srv+"/system"), badge) {
		t.Fatal("cache didn't notice a commit touching covered code")
	}
}

func TestWebDriftBadge(t *testing.T) {
	st, s, _ := repofixture.DriftedSpec(t)
	srv := newTestServer(t, st)
	sys := testutil.WebGet(t, srv+"/system")
	if !strings.Contains(sys, `<span class="badge stale" title="changed since last updated: app.go">may be stale</span>`) {
		t.Fatalf("system view badge missing:\n%s", sys)
	}
	page := testutil.WebGet(t, srv+"/spec/"+s.ID())
	if !strings.Contains(page, "change behavior") || !strings.Contains(page, "spec verified "+s.ID()) {
		t.Fatalf("spec page drift note missing:\n%s", page)
	}
}
