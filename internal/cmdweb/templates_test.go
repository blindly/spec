package cmdweb

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestRepositoryTemplatesCreateAndDraft(t *testing.T) {
	st, srv, token := SetupWeb(t)
	if err := os.Chdir(filepath.Join(st.Root, ".spec")); err != nil {
		t.Fatal(err)
	}
	for _, specType := range []string{"project", "feature", "task", "adr"} {
		testutil.WriteFile(t, st, ".spec/templates/"+specType+".md", "# {{.Title}}\n\n"+specType+" prompt at 100%\n")
		title := "New " + specType
		if err := cmdspec.CmdNew(io.Discard, io.Discard, specType, title); err != nil {
			t.Fatal(err)
		}
		s := st.Get(repo.Prefixes[specType] + "-001")
		if s == nil || s.Type() != specType || s.Title() != title ||
			!strings.Contains(s.Body, "# "+title+"\n\n"+specType+" prompt at 100%") {
			t.Fatalf("unexpected %s spec: %+v", specType, s)
		}
	}
	resp := testutil.PostForm(t, srv.URL+"/new", url.Values{"token": {token}, "type": {"feature"}, "title": {"Web feature"}})
	resp.Body.Close()
	if s := st.Get("FEAT-002"); resp.StatusCode != http.StatusSeeOther ||
		s == nil || !strings.Contains(s.Body, "# Web feature\n\nfeature prompt at 100%") {
		t.Fatalf("web creation returned %d, spec %+v", resp.StatusCode, s)
	}

	testutil.WriteFile(t, st, ".spec/config.yml", "agent: none\n")
	if err := cmdspec.CmdDraftFeature(io.Discard, io.Discard, "Offline feature"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get("FEAT-003"); s == nil || !strings.Contains(s.Body, "# Offline feature\n\nfeature prompt at 100%") {
		t.Fatalf("unexpected offline draft: %+v", s)
	}
}
