// Package agent holds LLM CLI resolution, execution, prompt building, and
// the output adapters that turn agent replies into usable documents.
package agent

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

// DumpOutput writes a truncated, delimited agent-output diagnostic.
func DumpOutput(w io.Writer, s string) {
	const max = 4096
	s = strings.TrimSpace(s)
	if len(s) > max {
		s = s[:max] + "\n… (truncated)"
	}
	fmt.Fprintf(w, "── agent output ──\n%s\n──\n", s)
}

// Body extracts a markdown body from agent output: strips any leading
// frontmatter block and surrounding code fences.
func Body(out string) string {
	s := strings.TrimSpace(out)
	if strings.HasPrefix(s, "---") {
		if _, body := spec.ParseFrontmatter(s); body != "" {
			s = strings.TrimSpace(body)
		}
	}
	// unwrap a single outer ``` fence
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		if j := strings.LastIndex(s, "```"); j >= 0 {
			s = s[:j]
		}
	}
	// drop leading prose before the first markdown heading — agents often
	// narrate ("I'll explore the repository…") before emitting the doc
	if i := strings.Index(s, "\n#"); i >= 0 || strings.HasPrefix(s, "#") {
		lines := strings.Split(s, "\n")
		for j, line := range lines {
			if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "#") {
				s = strings.Join(lines[j:], "\n")
				break
			}
		}
	}
	// some agents glue the narration straight onto the heading with no
	// newline ("…context first.# Title"); cut at the heading anyway
	if !strings.HasPrefix(s, "#") {
		if m := gluedHeading.FindStringIndex(s); m != nil {
			s = s[m[0]+1:]
		}
	}
	return strings.TrimSpace(s) + "\n"
}

// SkillDoc extracts a SKILL.md document — frontmatter block included — from
// agent output: drops narration before the opening --- and unwraps an outer
// code fence. Unlike Body the frontmatter stays: a SKILL.md is the whole
// file, not just a body.
func SkillDoc(out string) string {
	s := strings.TrimSpace(out)
	// cut prose (and an opening ``` fence) before the frontmatter block
	if !strings.HasPrefix(s, "---") {
		if i := strings.Index(s, "\n---"); i >= 0 {
			s = strings.TrimSpace(s[i+1:])
		}
	}
	// an odd ``` count means a fence wrapped the reply — drop the last one;
	// even counts are the document's own fenced blocks and stay
	fences := 0
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fences++
		}
	}
	if fences%2 == 1 {
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return s
}

var typeSuggestionPattern = regexp.MustCompile(`(?m)^\s*SPEC-TYPE-SUGGESTION:\s*(\w+)\s*:?\s*(.*)$`)

// gluedHeading matches a markdown heading fused onto narration-ending
// punctuation without a newline, e.g. "…explore first.# Title".
var gluedHeading = regexp.MustCompile(`[.!?]# `)

// ExtractTypeSuggestion strips the refine agent's SPEC-TYPE-SUGGESTION line
// from its output and returns the suggested type and reason. The suggestion
// is dropped when it names an unknown type (per valid) or the spec's current
// type.
func ExtractTypeSuggestion(output, current string, valid map[string]bool) (rest, suggested, reason string) {
	m := typeSuggestionPattern.FindStringSubmatch(output)
	rest = typeSuggestionPattern.ReplaceAllString(output, "")
	if m == nil {
		return rest, "", ""
	}
	t := strings.ToLower(m[1])
	if !valid[t] || t == current {
		return rest, "", ""
	}
	return rest, t, strings.TrimSpace(m[2])
}

// ReadmeExcerpt returns the first ~maxBytes of the repo README, if any.
func ReadmeExcerpt(root string, maxBytes int) string {
	s, _ := FindDoc(root, "README.md", "README.markdown", "README", "README.txt")
	if maxBytes > 0 && len(s) > maxBytes {
		s = strings.TrimSpace(s[:maxBytes]) + "\n…"
	}
	return s
}

// AgentsExcerpt returns the repo's agent-instructions doc (AGENTS.md
// preferred, else CLAUDE.md) and the filename it came from.
func AgentsExcerpt(root string) (string, string) {
	return FindDoc(root, "AGENTS.md", "CLAUDE.md")
}

// FindDoc returns the content and actual filename of the first non-empty
// file in root matching one of names, compared case-insensitively
// (README.MD, readme.md, … all match README.md). Earlier names take
// precedence.
func FindDoc(root string, names ...string) (string, string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", ""
	}
	for _, want := range names {
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(e.Name(), want) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, e.Name()))
			if err == nil && len(data) > 0 {
				return strings.TrimSpace(spec.ToUTF8(data)), e.Name()
			}
		}
	}
	return "", ""
}
