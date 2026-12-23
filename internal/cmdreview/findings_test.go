package cmdreview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyLowFindings(t *testing.T) {
	const (
		low      = "### low — app.go:2 — clarify the comment\n"
		findings = "\nverdict: findings\n"
	)
	for _, tc := range []struct {
		name, output string
		want         bool
	}{
		{"one", low + findings, true},
		{"multiple with descriptions", low + "reference: REQ-001\n\nThe comment is misleading, but the code is correct.\nA small wording change would help.\n\n" +
			"### low — docs/user guide.md:11 — clarify the example\nreference: style guide\nThe example is correct but could be shorter.\n" + findings, true},
		{"CRLF", strings.ReplaceAll(low+findings, "\n", "\r\n"), true},
		{"medium", "### medium — app.go:2 — bad output\n" + findings, false},
		{"high", "### high — app.go:2 — bad output\n" + findings, false},
		{"mixed", low + "### high — app.go:3 — bad output\n" + findings, false},
		{"missing severity", low + "### app.go:3 — another issue\n" + findings, false},
		{"unrecognized severity", low + "### urgent — app.go:3 — another issue\n" + findings, false},
		{"ambiguous severity", low + "### low/medium — app.go:3 — another issue\n" + findings, false},
		{"wrong separator", low + "### low - app.go:3 - another issue\n" + findings, false},
		{"wrong heading level", low + "#### medium — app.go:3 — another issue\n" + findings, false},
		{"malformed heading", low + "###medium\n" + findings, false},
		{"missing location", low + "### low — :3 — another issue\n" + findings, false},
		{"invalid line number", low + "### low — app.go:0 — another issue\n" + findings, false},
		{"line and column", low + "### low — app.go:3:4 — ambiguous location\n" + findings, false},
		{"line range", low + "### low — app.go:3-4 — another issue\n" + findings, false},
		{"missing title", low + "### low — app.go:3 —  \n" + findings, false},
		{"unordered list finding", low + "- app.go:3 — another issue\n" + findings, false},
		{"ordered list finding", low + "1. another issue in app.go\n" + findings, false},
		{"bold finding", low + "**High**: another issue\n" + findings, false},
		{"unknown plain label", low + "Urgent: another issue\n" + findings, false},
		{"plain severity label", low + "Medium: another issue\n" + findings, false},
		{"missing heading marker", low + "Unknown — app.go:3 — another issue\n" + findings, false},
		{"bare location and title", low + "app.go:3 — another issue\n" + findings, false},
		{"second description block", low + "The comment is unclear.\n\nThis other behavior may break.\n" + findings, false},
		{"unexpected preamble", "Here are the findings.\n" + low + findings, false},
		{"wrapped report", "```markdown\n" + low + findings + "```\n", false},
		{"no findings", findings, false},
		{"low prose only", "The reviewer thought the severity was low.\n" + findings, false},
		{"missing verdict", low, false},
		{"invalid verdict", low + "verdict: low\n", false},
		{"contradictory verdicts", "verdict: clean\n" + low + findings, false},
		{"invalid earlier verdict", low + "verdict: unclear\n" + findings, false},
		{"trailing text", low + findings + "another issue\n", false},
		{"clean verdict", low + "verdict: clean\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := onlyLowFindings(tc.output); got != tc.want {
				t.Fatalf("onlyLowFindings(%q) = %t, want %t", tc.output, got, tc.want)
			}
		})
	}
}

// SeverityClean gates severity mode on clean verdicts: the report body must
// be free of finding headings — a clean verdict contradicted by findings is
// ambiguous and fails closed.
func TestSeverityClean(t *testing.T) {
	root := t.TempDir()
	if (ReviewResult{Findings: true}).SeverityClean(root) {
		t.Fatal("a findings verdict passed as clean")
	}
	if !(ReviewResult{}).SeverityClean(root) {
		t.Fatal("a report-less result (clean-tree skip) should pass")
	}
	result := ReviewResult{ReportPath: "review.md"}
	if result.SeverityClean(root) {
		t.Fatal("an unreadable report passed")
	}
	path := filepath.Join(root, result.ReportPath)
	const report = "# spec review report\n\n" + reviewOutputMarker
	for _, tc := range []struct {
		name, output string
		want         bool
	}{
		{"no findings", "Checked the diff; nothing wrong.\nverdict: clean\n", true},
		{"empty", "verdict: clean\n", true},
		{"notes heading", "### Notes\n\nNo issues.\nverdict: clean\n", true},
		{"severity word in prose", "The severity would be medium if it mattered.\nverdict: clean\n", true},
		{"low finding", "### low — app.go:2 — nit\nverdict: clean\n", false},
		{"medium finding", "### medium — app.go:2 — bug\nverdict: clean\n", false},
		{"critical finding", "### critical — app.go:2 — bug\nverdict: clean\n", false},
		{"uppercase severity", "### HIGH — app.go:2 — bug\nverdict: clean\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(report+tc.output), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := result.SeverityClean(root); got != tc.want {
				t.Fatalf("SeverityClean for output %q = %t, want %t", tc.output, got, tc.want)
			}
		})
	}
}

func TestOnlyLowFindingsReadsSavedReport(t *testing.T) {
	root := t.TempDir()
	result := ReviewResult{ReportPath: "review.md", Findings: true}
	if result.OnlyLowFindings(root) {
		t.Fatal("an unreadable report passed")
	}
	const finding = "### low — app.go:2 — clarify the comment\n\nverdict: findings\n"
	path := filepath.Join(root, result.ReportPath)
	for _, tc := range []struct {
		content string
		want    bool
	}{
		{finding, false}, // not a saved report: no reviewer-output section
		{"# spec review report\n\n- Files: medium.go\n" + reviewOutputMarker + finding, true},
		{"# spec review report\n\n" + finding + reviewOutputMarker + "verdict: findings\n", false},
	} {
		if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := result.OnlyLowFindings(root); got != tc.want {
			t.Fatalf("OnlyLowFindings for report %q = %t, want %t", tc.content, got, tc.want)
		}
	}
}
