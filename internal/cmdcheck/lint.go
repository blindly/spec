package cmdcheck

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// lintRules are the stable rule names accepted by lint_ignore config and
// spec frontmatter. "all" suppresses everything for its scope.
var lintRules = []string{"empty-section", "unchecked-criteria", "unsatisfied-dependency"}

type lintFinding struct {
	rule    string
	section string
	message string
}

// lintSuppressed reports whether rule is disabled globally or for s. Both
// config `lint_ignore:` and a spec's own `lint_ignore:` frontmatter accept
// individual rule names or "all".
func lintSuppressed(cfg config.Config, s spec.Spec, rule string) bool {
	match := func(list []string) bool {
		for _, v := range list {
			v = strings.TrimSpace(v)
			if v == "all" || v == rule {
				return true
			}
		}
		return false
	}
	return match(cfg.LintIgnore) || match(s.Field("lint_ignore"))
}

// lintScannableSpec reports whether s participates in semantic lint: live,
// typed, and past draft. Drafts are legitimate unfinished workspace, and
// archived/idea objects are not living specs.
func lintScannableSpec(cfg config.Config, s spec.Spec) bool {
	if s.Archived || s.IsIdea() || !repo.SpecTypes[s.Type()] {
		return false
	}
	return s.Status() != "draft" && !cfg.IsDone(s.Status())
}

// SpecSectionBody returns the text under the given level-two heading up to
// the next level-two heading, skipping heading detection inside fenced code
// blocks. The bool reports whether the heading was found.
func SpecSectionBody(body, heading string) (string, bool) {
	var b strings.Builder
	var fence repo.MarkdownFence
	found := false
	active := false
	for _, line := range strings.Split(body, "\n") {
		inFence := fence.Contains(line)
		if !inFence && strings.HasPrefix(line, "## ") {
			name := strings.TrimSpace(line[3:])
			if active {
				break
			}
			if strings.EqualFold(name, heading) {
				found = true
				active = true
				continue
			}
			continue
		}
		if active {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String(), found
}

// sectionHasContent reports whether a section contains something an author
// actually wrote. Blank lines, HTML comments, bare list markers, and
// placeholder lines do not count; a real sentence or item does.
func sectionHasContent(text string) bool {
	inComment := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if inComment {
			if strings.Contains(line, "-->") {
				inComment = false
			}
			continue
		}
		if strings.HasPrefix(line, "<!--") {
			if !strings.Contains(line, "-->") {
				inComment = true
			}
			continue
		}
		trimmed := strings.TrimSpace(stripListMarker(line))
		if trimmed == "" {
			continue // bare "- ", "*", "1." marker
		}
		if isPlaceholderLine(trimmed) {
			continue
		}
		return true
	}
	return false
}

// stripListMarker removes a leading ordered or unordered list marker,
// including an optional checkbox, leaving the item text.
func stripListMarker(line string) string {
	rest := line
	if len(rest) > 0 && (rest[0] == '-' || rest[0] == '*' || rest[0] == '+') {
		rest = rest[1:]
	} else {
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i > 0 && i < len(rest) && rest[i] == '.' {
			rest = rest[i+1:]
		}
	}
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "[ ]") || strings.HasPrefix(rest, "[x]") || strings.HasPrefix(rest, "[X]") {
		rest = rest[3:]
	}
	return rest
}

// isPlaceholderLine reports whether a line is only an untouched template
// placeholder (TODO marker or the unexpanded title token).
func isPlaceholderLine(line string) bool {
	switch {
	case bareTodoPattern.MatchString(line),
		todoItemPattern.MatchString(line),
		addressesPattern.MatchString(line),
		line == "# {{.Title}}":
		return true
	}
	return false
}

// UncheckedCriteria counts unchecked (`- [ ]`) checkbox items in the
// Acceptance Criteria section, and whether the section has any checkbox.
func UncheckedCriteria(text string) (unchecked, total int) {
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "- [ ]"):
			unchecked++
			total++
		case strings.HasPrefix(line, "- [x]"), strings.HasPrefix(line, "- [X]"):
			total++
		}
	}
	return unchecked, total
}

// lintSpec applies the enabled rules to one spec and returns its findings.
func lintSpec(root string, cfg config.Config, byID map[string]spec.Spec, s spec.Spec) []lintFinding {
	var out []lintFinding
	if !lintSuppressed(cfg, s, "empty-section") {
		for _, sec := range repo.RequiredSectionsFor(root, s.Type()) {
			text, found := SpecSectionBody(s.Body, sec)
			if found && !sectionHasContent(text) {
				out = append(out, lintFinding{
					rule:    "empty-section",
					section: sec,
					message: fmt.Sprintf("required section %q is empty", sec),
				})
			}
		}
	}
	if s.Status() == "implemented" && !lintSuppressed(cfg, s, "unchecked-criteria") {
		if text, found := SpecSectionBody(s.Body, "Acceptance Criteria"); found {
			unchecked, total := UncheckedCriteria(text)
			if total > 0 && unchecked > 0 {
				out = append(out, lintFinding{
					rule:    "unchecked-criteria",
					section: "Acceptance Criteria",
					message: fmt.Sprintf("implemented but %d of %d acceptance criteria are unchecked", unchecked, total),
				})
			}
		}
	}
	if !lintSuppressed(cfg, s, "unsatisfied-dependency") {
		switch s.Type() {
		case "project", "feature":
			if s.Status() == "implemented" {
				for _, dep := range s.Field("depends_on") {
					d := RoadmapDependencyState(cfg, byID, dep)
					if !d.Missing && !d.Satisfied {
						out = append(out, lintFinding{
							rule:    "unsatisfied-dependency",
							message: fmt.Sprintf("implemented but dependency %s is %s (not satisfied)", dep, d.Status),
						})
					}
				}
			}
		}
	}
	return out
}

// lintSpecs returns findings for every scannable spec, in spec-id order.
func lintSpecs(root string, cfg config.Config, specs []spec.Spec) map[string][]lintFinding {
	byID := make(map[string]spec.Spec, len(specs))
	for _, s := range specs {
		byID[s.ID()] = s
	}
	out := map[string][]lintFinding{}
	for _, s := range specs {
		if !lintScannableSpec(cfg, s) {
			continue
		}
		if findings := lintSpec(root, cfg, byID, s); len(findings) > 0 {
			out[s.ID()] = findings
		}
	}
	return out
}

// reportLint prints advisory findings grouped by spec id. It returns the
// number of findings; callers never treat them as check failures.
func reportLint(root string, cfg config.Config, specs []spec.Spec, out io.Writer) int {
	bySpec := lintSpecs(root, cfg, specs)
	ids := make([]string, 0, len(bySpec))
	for id := range bySpec {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	count := 0
	for _, id := range ids {
		for _, f := range bySpec[id] {
			fmt.Fprintf(out, "WARN  %s: %s (lint: %s)\n", id, f.message, f.rule)
			count++
		}
	}
	return count
}
