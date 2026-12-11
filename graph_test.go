package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphDefaultOutputUnchanged(t *testing.T) {
	setupRepo(t)
	st, err := mustStore()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := st.Create("project", "Proj", "# p\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: x\n", map[string][]string{"status": {"implemented"}})
	b, _ := st.Create("feature", "Dep", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"implemented"}})
	if err := setSpecMeta(&b, map[string][]string{"depends_on": {a.ID()}}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := cmdGraph(&buf, &bytes.Buffer{}, false); err != nil {
		t.Fatal(err)
	}
	want := b.ID() + " --> " + a.ID() + "\n"
	if buf.String() != want {
		t.Fatalf("default output = %q, want %q", buf.String(), want)
	}

	buf.Reset()
	if err := cmdGraph(&buf, &bytes.Buffer{}, true); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buf.String(), "graph TD\n") || !strings.Contains(buf.String(), b.ID()) {
		t.Fatalf("mermaid output missing nodes:\n%s", buf.String())
	}
}

func TestGraphEdgeKindsAndJSON(t *testing.T) {
	st := setupRepo(t)
	proj, _ := st.Create("project", "Proj", "# p\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: x\n\nUse {fact:domain}.\n", map[string][]string{"status": {"implemented"}})
	feat, _ := st.Create("feature", "Feat", "# f\n\n## Summary\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"implemented"}})
	if err := setSpecMeta(&feat, map[string][]string{"covers": {"graph.go"}, "depends_on": {proj.ID()}}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := cmdGraphOpts(&buf, &bytes.Buffer{}, graphOpts{Format: "json", Kinds: []string{"all"}}); err != nil {
		t.Fatal(err)
	}
	var data graphData
	if err := json.Unmarshal(buf.Bytes(), &data); err != nil {
		t.Fatalf("json decode: %v\n%s", err, buf.String())
	}
	seen := map[string]bool{}
	for _, e := range data.Edges {
		seen[e.Kind] = true
	}
	for _, k := range []string{edgeDepends, edgeCovers, edgeReq, edgeFact} {
		if !seen[k] {
			t.Errorf("missing %s edge in %+v", k, data.Edges)
		}
	}
	if !strings.Contains(buf.String(), `"from": "`+feat.ID()+`"`) {
		t.Errorf("json missing feature node:\n%s", buf.String())
	}
}

func TestGraphEdgesFilterAndValidation(t *testing.T) {
	setupRepo(t)
	for _, k := range []string{"deps", "covers", "reqs", "facts", "all"} {
		if _, err := graphKindSet([]string{k}); err != nil {
			t.Errorf("kind %s rejected: %v", k, err)
		}
	}
	if _, err := graphKindSet([]string{"bogus"}); err == nil {
		t.Error("expected unknown edge kind to fail")
	}
	if err := cmdGraphOpts(&bytes.Buffer{}, &bytes.Buffer{}, graphOpts{Format: "xml"}); err == nil {
		t.Error("expected unknown format to fail")
	}
}

func TestGraphImpact(t *testing.T) {
	st := setupRepo(t)
	base, _ := st.Create("project", "Base", "# p\n\n## Overview\n\no\n\n## Requirements\n\n- REQ-001: x\n", map[string][]string{"status": {"implemented"}})
	mid, _ := st.Create("feature", "Mid", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"implemented"}})
	top, _ := st.Create("feature", "Top", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"implemented"}})
	_ = setSpecMeta(&mid, map[string][]string{"depends_on": {base.ID()}, "covers": {"drift.go"}})
	_ = setSpecMeta(&top, map[string][]string{"depends_on": {mid.ID()}})

	byID, err := impactSet(st.Specs(), base.ID())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{base.ID(), mid.ID(), top.ID()} {
		if !containsStr(byID.Impacted, want) {
			t.Errorf("id impact missing %s: %v", want, byID.Impacted)
		}
	}

	byFile, err := impactSet(st.Specs(), "drift.go")
	if err != nil {
		t.Fatal(err)
	}
	if byFile.Kind != "file" {
		t.Errorf("kind = %q, want file", byFile.Kind)
	}
	for _, want := range []string{mid.ID(), top.ID()} {
		if !containsStr(byFile.Impacted, want) {
			t.Errorf("file impact missing %s: %v", want, byFile.Impacted)
		}
	}

	if _, err := impactSet(st.Specs(), "nope.go"); err == nil {
		t.Error("expected unknown file/id to fail")
	}

	var buf bytes.Buffer
	if err := cmdGraphOpts(&buf, &bytes.Buffer{}, graphOpts{Format: "json", Impact: base.ID()}); err != nil {
		t.Fatal(err)
	}
	var res impactResult
	if err := json.Unmarshal(buf.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Impacted) != 3 {
		t.Errorf("json impact = %v, want 3 ids", res.Impacted)
	}
}

func TestGraphImpactFileRelativePath(t *testing.T) {
	st := setupRepo(t)
	_ = os.WriteFile(filepath.Join(st.Root, "drift.go"), []byte("package main\n"), 0o644)
	feat, _ := st.Create("feature", "Cov", "# f\n\n## Summary\n\ns\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [ ] x\n", map[string][]string{"status": {"implemented"}})
	_ = setSpecMeta(&feat, map[string][]string{"covers": {"drift.go"}})
	res, err := impactSet(st.Specs(), "./drift.go")
	if err != nil {
		t.Fatal(err)
	}
	if !containsStr(res.Impacted, feat.ID()) {
		t.Errorf("relative path impact = %v, want %s", res.Impacted, feat.ID())
	}
}
