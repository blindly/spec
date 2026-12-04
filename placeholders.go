package main

import (
	"fmt"
	"regexp"
	"strings"
)

// placeholderFinding is one unresolved template placeholder line in a spec
// body (FEAT-064).
type placeholderFinding struct {
	line    int    // 1-based line number in the body
	section string // nearest preceding level-two heading, or "(top)"
	text    string // trimmed line content
}

var (
	bareTodoPattern  = regexp.MustCompile(`^TODO\b`)
	todoItemPattern  = regexp.MustCompile(`^(?:[-*+]|\d+\.)\s+(?:\[[ xX]\]\s+)?TODO\b`)
	addressesPattern = regexp.MustCompile(`^Addresses:\s*TODO\b`)
)

// unresolvedPlaceholders scans a spec body for untouched template
// placeholder lines. Lines inside fenced code blocks are skipped so specs
// may quote the templates as documentation examples. Matching is
// case-sensitive and word-boundaried: prose mentioning the marker
// mid-sentence is not a finding.
func unresolvedPlaceholders(body string) []placeholderFinding {
	var out []placeholderFinding
	section := "(top)"
	inFence := false
	fenceChar := byte(0)
	for i, raw := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			c := trimmed[0]
			if !inFence {
				inFence = true
				fenceChar = c
			} else if c == fenceChar {
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(raw, "## ") {
			section = strings.TrimSpace(raw[3:])
			continue
		}
		switch {
		case bareTodoPattern.MatchString(trimmed),
			todoItemPattern.MatchString(trimmed),
			addressesPattern.MatchString(trimmed),
			trimmed == "# {{.Title}}":
			out = append(out, placeholderFinding{line: i + 1, section: section, text: trimmed})
		}
	}
	return out
}

// formatPlaceholderFindings renders findings as indented lines for error
// messages in the accept/apply gates.
func formatPlaceholderFindings(findings []placeholderFinding) string {
	var b strings.Builder
	for _, f := range findings {
		fmt.Fprintf(&b, "\n  %s line %d: %s", f.section, f.line, f.text)
	}
	return b.String()
}

// placeholderScanSpec reports whether s is in scope for placeholder
// warnings in spec check: a typed spec past draft that is not retired.
func placeholderScanSpec(cfg Config, s Spec) bool {
	if s.Archived || s.IsIdea() || !specTypes[s.Type()] {
		return false
	}
	return s.Status() != "draft" && !cfg.isDone(s.Status())
}
