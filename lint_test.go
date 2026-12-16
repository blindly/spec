package main

import (
	"bytes"
	"strings"
	"testing"
)

func lintFeatureBody(summary, ac string) string {
	return "# t\n\n## Summary\n\n" + summary + "\n\n## Motivation\n\nm\n\n## Requirements\n\nAddresses: REQ-001\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n" + ac + "\n"
}

func TestSectionHasContent(t *testing.T) {
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"empty", "", false},
		{"blank lines", "\n\n   \n", false},
		{"html comment", "<!-- fill this in -->", false},
		{"multi-line comment", "<!--\nstill empty\n-->", false},
		{"bare bullet", "- ", false},
		{"todo", "TODO", false},
		{"todo hint", "TODO: Describe the project.", false},
		{"addresses stub", "Addresses: TODO (list REQ-xxx ids)", false},
		{"real sentence", "The system does a thing.", true},
		{"real bullet", "- Implement the thing", true},
		{"checklist", "- [ ] Implement the thing", true},
		{"comment plus text", "<!-- note -->\nReal content.", true},
	}
	for _, tc := range cases {
		if got := sectionHasContent(tc.text); got != tc.want {
			t.Errorf("%s: sectionHasContent(%q) = %v, want %v", tc.name, tc.text, got, tc.want)
		}
	}
}

func TestSpecSectionBodyRespectsFences(t *testing.T) {
	body := "# t\n\n## Design\n\n```markdown\n## Acceptance Criteria\n```\n\nreal design\n\n## Acceptance Criteria\n\n- [x] done\n"
	design, found := specSectionBody(body, "Design")
	if !found || !strings.Contains(design, "real design") {
		t.Fatalf("design section = %q found=%v", design, found)
	}
	if strings.Contains(design, "- [x] done") {
		t.Fatalf("design section should stop at the next real heading:\n%s", design)
	}
	ac, found := specSectionBody(body, "Acceptance Criteria")
	if !found || !strings.Contains(ac, "- [x] done") {
		t.Fatalf("acceptance criteria section = %q found=%v", ac, found)
	}
}

func TestLintEmptySection(t *testing.T) {
	st := setupRepo(t)
	cfg := loadConfig(st.Root)
	s := Spec{Meta: map[string][]string{"id": {"FEAT-900"}, "type": {"feature"}, "status": {"proposed"}},
		Body: lintFeatureBody("TODO", "- [ ] x")}
	findings := lintSpec(t.TempDir(), cfg, map[string]Spec{s.ID(): s}, s)
	if !hasRule(findings, "empty-section") {
		t.Fatalf("expected empty-section finding, got %+v", findings)
	}
}

func TestLintUncheckedCriteriaOnlyWhenImplemented(t *testing.T) {
	st := setupRepo(t)
	cfg := loadConfig(st.Root)
	mk := func(status string) Spec {
		return Spec{Meta: map[string][]string{"id": {"FEAT-901"}, "type": {"feature"}, "status": {status}},
			Body: lintFeatureBody("s", "- [x] done\n- [ ] not done")}
	}
	proposed := mk("proposed")
	if hasRule(lintSpec(t.TempDir(), cfg, map[string]Spec{proposed.ID(): proposed}, proposed), "unchecked-criteria") {
		t.Fatal("proposed spec must not warn about unchecked criteria")
	}
	impl := mk("implemented")
	if !hasRule(lintSpec(t.TempDir(), cfg, map[string]Spec{impl.ID(): impl}, impl), "unchecked-criteria") {
		t.Fatal("implemented spec with unchecked criteria should warn")
	}
	allDone := Spec{Meta: map[string][]string{"id": {"FEAT-902"}, "type": {"feature"}, "status": {"implemented"}},
		Body: lintFeatureBody("s", "- [x] done\n- [x] also")}
	if hasRule(lintSpec(t.TempDir(), cfg, map[string]Spec{allDone.ID(): allDone}, allDone), "unchecked-criteria") {
		t.Fatal("all-checked implemented spec should not warn")
	}
}

func TestLintUnsatisfiedDependency(t *testing.T) {
	st := setupRepo(t)
	cfg := loadConfig(st.Root)
	dep := Spec{Meta: map[string][]string{"id": {"FEAT-910"}, "type": {"feature"}, "status": {"proposed"}},
		Body: lintFeatureBody("s", "- [x] x")}
	impl := Spec{Meta: map[string][]string{"id": {"FEAT-911"}, "type": {"feature"}, "status": {"implemented"},
		"depends_on": {"FEAT-910"}},
		Body: lintFeatureBody("s", "- [x] x")}
	byID := map[string]Spec{dep.ID(): dep, impl.ID(): impl}
	if !hasRule(lintSpec(t.TempDir(), cfg, byID, impl), "unsatisfied-dependency") {
		t.Fatal("implemented feature with an unimplemented dependency should warn")
	}
	dep.Meta["status"] = []string{"implemented"}
	byID[dep.ID()] = dep
	if hasRule(lintSpec(t.TempDir(), cfg, byID, impl), "unsatisfied-dependency") {
		t.Fatal("satisfied dependency should not warn")
	}
}

func TestLintSuppression(t *testing.T) {
	st := setupRepo(t)
	cfg := loadConfig(st.Root)
	s := Spec{Meta: map[string][]string{"id": {"FEAT-920"}, "type": {"feature"}, "status": {"implemented"}},
		Body: lintFeatureBody("s", "- [ ] x")}
	specLintIgnore := s
	specLintIgnore.Meta["lint_ignore"] = []string{"unchecked-criteria"}
	if hasRule(lintSpec(t.TempDir(), cfg, map[string]Spec{s.ID(): specLintIgnore}, specLintIgnore), "unchecked-criteria") {
		t.Fatal("spec-level lint_ignore should suppress the rule")
	}
	globalCfg := cfg
	globalCfg.LintIgnore = []string{"all"}
	if hasRule(lintSpec(t.TempDir(), globalCfg, map[string]Spec{s.ID(): s}, s), "unchecked-criteria") {
		t.Fatal("config lint_ignore all should suppress the rule")
	}
}

func TestReportLintCountsAndFormats(t *testing.T) {
	cfg := defaultConfig()
	s := Spec{Meta: map[string][]string{"id": {"FEAT-930"}, "type": {"feature"}, "status": {"implemented"}},
		Body: lintFeatureBody("s", "- [ ] x")}
	var buf bytes.Buffer
	if n := reportLint(t.TempDir(), cfg, []Spec{s}, &buf); n == 0 {
		t.Fatal("expected findings")
	}
	out := buf.String()
	if !strings.Contains(out, "FEAT-930") || !strings.Contains(out, "lint:") {
		t.Fatalf("unexpected lint output:\n%s", out)
	}
}

func TestLintSkipsDraftsAndArchived(t *testing.T) {
	cfg := defaultConfig()
	draft := Spec{Meta: map[string][]string{"id": {"FEAT-940"}, "type": {"feature"}, "status": {"draft"}},
		Body: lintFeatureBody("s", "- [ ] x")}
	archived := Spec{Meta: map[string][]string{"id": {"FEAT-941"}, "type": {"feature"}, "status": {"implemented"}},
		Body: lintFeatureBody("s", "- [ ] x"), Archived: true}
	if got := lintSpecs(t.TempDir(), cfg, []Spec{draft, archived}); len(got) != 0 {
		t.Fatalf("draft/archived specs should be skipped, got %+v", got)
	}
}

func hasRule(findings []lintFinding, rule string) bool {
	for _, f := range findings {
		if f.rule == rule {
			return true
		}
	}
	return false
}
