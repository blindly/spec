package cmdweb

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestTaskQueuesAndArchive(t *testing.T) {
	st, srv, token := SetupWeb(t)
	resp := testutil.PostForm(t, srv.URL+"/new", url.Values{"token": {token}, "type": {"task"}, "title": {"Fix parser"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("web creation status = %d", resp.StatusCode)
	}
	active := st.Get("TASK-001")
	if active == nil {
		t.Fatal("web task was not created")
	}
	form := url.Values{"token": {token}, "type": {"feature"}, "status": {"accepted"}, "body": {"# incomplete"}}
	resp = testutil.PostForm(t, srv.URL+"/edit/"+active.ID(), form)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || !strings.Contains(string(body), "missing required section") || st.Get(active.ID()).Status() != "draft" {
		t.Fatalf("invalid web edit was not rejected: %v\n%s", err, body)
	}
	form.Set("body", active.Body)
	resp = testutil.PostForm(t, srv.URL+"/edit/"+active.ID(), form)
	resp.Body.Close()
	if got := st.Get(active.ID()); resp.StatusCode != http.StatusSeeOther || got.Type() != "task" || got.Status() != "accepted" {
		t.Fatalf("web edit changed type or failed: %+v (%d)", got, resp.StatusCode)
	}
	done := repofixture.TaskWithStatus(t, st, "Completed fix", "implemented")
	rejected := repofixture.TaskWithStatus(t, st, "Rejected fix", "rejected")
	live := testutil.FeatureWithStatus(t, st, "Live behavior", "implemented")
	if err := repo.SetSpecMeta(st.Get(live), map[string][]string{"depends_on": {done.ID()}}); err != nil {
		t.Fatal(err)
	}
	flight := cli.InFlightSpecs(st, config.DefaultConfig())
	if len(flight) != 1 || flight[0].ID() != active.ID() {
		t.Fatalf("incorrect queue: %+v", flight)
	}
	for _, tc := range []struct{ path, want, absent string }{
		{"/board", active.ID(), done.ID()},
		{"/board", active.ID(), rejected.ID()},
		{"/board?all=1", rejected.ID(), done.ID()},
		{"/system", live, "TASK-"},
		{"/spec/" + done.ID(), done.ID(), "may be stale"},
	} {
		page := testutil.WebGet(t, srv.URL+tc.path)
		if !strings.Contains(page, tc.want) || strings.Contains(page, tc.absent) {
			t.Errorf("%s missing %q or contains %q", tc.path, tc.want, tc.absent)
		}
	}
	var out bytes.Buffer
	if err := cmdreport.CmdRoadmap(&out, io.Discard, ""); err != nil || !strings.Contains(out.String(), active.ID()) || strings.Contains(out.String(), done.ID()) {
		t.Fatalf("incorrect roadmap: %v\n%s", err, &out)
	}
	project, err := st.Create("project", "Example", repo.TemplateFor("project", "Example"), map[string][]string{"status": {"implemented"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{live, project.ID()} {
		if err := cmdspec.CmdArchive(io.Discard, []string{id}); err == nil {
			t.Errorf("implemented %s archived without force", id)
		}
	}
	if err := cmdspec.CmdArchive(io.Discard, []string{done.ID(), rejected.ID()}); err != nil {
		t.Fatal(err)
	}
	if archived := st.Get(done.ID()); !archived.Archived || st.TypeDirOf(*archived) != "tasks" {
		t.Fatalf("task archive path = %s", archived.Path)
	}
	out.Reset()
	if err := cmdreport.CmdSearch(&out, io.Discard, done.ID()); err != nil || !strings.Contains(out.String(), "[archived]") {
		t.Fatalf("search omitted archived task: %v\n%s", err, &out)
	}
}
