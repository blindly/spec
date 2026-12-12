package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func decodeJSON(t *testing.T, raw []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw)
	}
}

func TestLSJSON(t *testing.T) {
	st := setupRepo(t)
	if _, err := st.Create("feature", "Thing", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", nil); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := cmdList(&buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res lsJSON
	decodeJSON(t, buf.Bytes(), &res)
	if len(res.Specs) != 1 || res.Specs[0].Path == "" || strings.Contains(res.Specs[0].Path, "\\") {
		t.Fatalf("unexpected ls json: %+v", res)
	}
}

func TestInboxJSON(t *testing.T) {
	st := setupRepo(t)
	if _, err := st.Create("idea", "An idea", "# i\n\nNotes\n", nil); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := cmdInbox(nil, &buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res inboxJSON
	decodeJSON(t, buf.Bytes(), &res)
	if len(res.Ideas) != 1 || res.Ideas[0].ID == "" {
		t.Fatalf("unexpected inbox json: %+v", res)
	}
}

func TestStatusJSON(t *testing.T) {
	st := setupRepo(t)
	proj, _ := st.Create("project", "P", "# p\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: x\n", map[string][]string{"status": {"implemented"}})
	_ = proj
	var buf bytes.Buffer
	if err := statusReport(&buf, &bytes.Buffer{}, true); err != nil {
		t.Fatal(err)
	}
	var res jsonStatus
	decodeJSON(t, buf.Bytes(), &res)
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

func TestDriftJSONNoGit(t *testing.T) {
	setupRepo(t)
	// setupRepo is not a git repo, so drift should emit the "no git" shape.
	var buf bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res driftJSON
	decodeJSON(t, buf.Bytes(), &res)
	if res.Git || res.Specs == nil || res.Uncovered == nil {
		t.Fatalf("unexpected no-git drift json: %+v", res)
	}
}

func TestDriftJSONRejectsReview(t *testing.T) {
	setupRepo(t)
	err := cmdDrift(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, []string{"--json", "--review"})
	if err == nil || !strings.Contains(err.Error(), "--review") {
		t.Fatalf("expected --json/--review conflict, got %v", err)
	}
}

func TestRoadmapJSON(t *testing.T) {
	st := setupRepo(t)
	base, _ := st.Create("feature", "Base", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", nil)
	dep, _ := st.Create("feature", "Dep", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", nil)
	_ = setSpecMeta(&dep, map[string][]string{"depends_on": {base.ID()}})

	var buf bytes.Buffer
	if err := cmdRoadmapJSON(&buf, "", false); err != nil {
		t.Fatal(err)
	}
	var res roadmapJSON
	decodeJSON(t, buf.Bytes(), &res)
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
	setupRepo(t)
	if err := cmdRoadmapJSON(&bytes.Buffer{}, "ROADMAP.md", false); err == nil {
		t.Fatal("expected file argument to be rejected in json mode")
	}
}

func TestDriftJSONProvenance(t *testing.T) {
	st := setupRepo(t)
	commit := gitInit(t, st)
	s := liveFeature(t, st, "jd", "app.go")
	writeFile(t, st, "app.go", "1")
	writeFile(t, st, "extra.go", "1")
	commit("spec + code")
	editSpecBody(t, st, s)
	writeFile(t, st, "extra.go", "2")
	commit("spec + code again")
	writeFile(t, st, "app.go", "2")
	writeFile(t, st, "extra.go", "3")
	commit("change both")
	var buf bytes.Buffer
	if err := cmdDrift(strings.NewReader(""), &buf, &bytes.Buffer{}, []string{"--json"}); err != nil {
		t.Fatal(err)
	}
	var res driftJSON
	decodeJSON(t, buf.Bytes(), &res)
	if len(res.Specs) != 1 {
		t.Fatalf("want one stale spec: %+v", res.Specs)
	}
	got := res.Specs[0]
	if got.ID != s.ID() || !containsStr(got.Files, "app.go") || !containsStr(got.ExplicitFiles, "app.go") {
		t.Fatalf("explicit files wrong: %+v", got)
	}
	if !containsStr(got.InferredFiles, "extra.go") {
		t.Fatalf("inferred_files wrong: %+v", got)
	}
	if containsStr(got.Files, "extra.go") {
		t.Fatalf("files must stay explicit-only: %+v", got.Files)
	}
}
