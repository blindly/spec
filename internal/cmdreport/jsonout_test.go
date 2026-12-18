package cmdreport

import (
	"bytes"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/testutil"
)

func TestLSJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	if _, err := st.Create("feature", "Thing", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", nil); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := CmdList(&buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res lsJSON
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if len(res.Specs) != 1 || res.Specs[0].Path == "" || strings.Contains(res.Specs[0].Path, "\\") {
		t.Fatalf("unexpected ls json: %+v", res)
	}
}

func TestStatusJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	proj, _ := st.Create("project", "P", "# p\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: x\n", map[string][]string{"status": {"implemented"}})
	_ = proj
	var buf bytes.Buffer
	if err := StatusReport(&buf, &bytes.Buffer{}, true); err != nil {
		t.Fatal(err)
	}
	var res JsonStatus
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if res.Cycle == nil || res.Git == nil {
		t.Fatalf("arrays must be non-null: %+v", res)
	}
	if res.Requirements.Total != 1 {
		t.Fatalf("requirements total = %d, want 1", res.Requirements.Total)
	}
	if res.ByType["project"] != 1 {
		t.Fatalf("by_type project = %d", res.ByType["project"])
	}
}

func TestRoadmapJSON(t *testing.T) {
	st := testutil.SetupFiles(t)
	base, _ := st.Create("feature", "Base", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", nil)
	dep, _ := st.Create("feature", "Dep", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", nil)
	_ = repo.SetSpecMeta(&dep, map[string][]string{"depends_on": {base.ID()}})

	var buf bytes.Buffer
	if err := CmdRoadmapJSON(&buf, "", false); err != nil {
		t.Fatal(err)
	}
	var res RoadmapJSON
	testutil.DecodeJSON(t, buf.Bytes(), &res)
	if res.Mode != "operational" {
		t.Fatalf("mode = %q", res.Mode)
	}
	if len(res.Ready) != 1 || len(res.Blocked) != 1 {
		t.Fatalf("ready=%d blocked=%d", len(res.Ready), len(res.Blocked))
	}
	if res.Blocked[0].Blockers[0].ID != base.ID() {
		t.Fatalf("blocker = %+v", res.Blocked[0].Blockers)
	}
}

func TestRoadmapJSONRejectsFile(t *testing.T) {
	testutil.SetupFiles(t)
	if err := CmdRoadmapJSON(&bytes.Buffer{}, "ROADMAP.md", false); err == nil {
		t.Fatal("expected file argument to be rejected in json mode")
	}
}
