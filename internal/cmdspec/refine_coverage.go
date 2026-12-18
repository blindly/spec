package cmdspec

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
)

// The configured status order is the lifecycle. When implemented isn't listed,
// all configured active statuses are before that boundary.
func refinesCoverage(cfg config.Config, s spec.Spec) bool {
	status := s.Status()
	if s.Type() != "feature" || s.Archived || cfg.IsDone(status) || status == "deprecated" || status == "rejected" {
		return false
	}
	for _, candidate := range cfg.Statuses {
		if candidate == "implemented" {
			break
		}
		if candidate == status {
			return true
		}
	}
	return false
}

const coverageRefineInstructions = `
- This feature needs covers: before apply if the spec-ready gate is enabled.
  If you can identify its expected implementation surface, add one final
  machine line, after the body and any type suggestion:
  SPEC-COVERS: agent.go, commands.go, spec_test.go
  List concrete repository-relative paths, comma-separated (no commas in paths).
  Include likely implementation files, direct tests, docs/help, and templates
  as relevant. New files are fine when clearly part of the design. Don't list
  broad guesses such as the whole repo or use recent changes or drift as the
  basis for coverage. This only adds to existing coverage; omit the line if unsure.
`

// extractCoverageProposal recognizes only the last nonblank line. Even an
// invalid proposal is stripped, but an ordinary mention inside the body stays.
func extractCoverageProposal(output string) (rest string, proposal []string, err error) {
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if i < len(lines)-1 {
			line = strings.TrimSuffix(line, "\r") // CRLF delimiter, not a path character
		}
		raw, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "SPEC-COVERS:")
		if !ok {
			break
		}
		rest = strings.Join(lines[:i], "\n")
		seen := map[string]bool{}
		for j, entry := range strings.Split(raw, ",") {
			p, err := normalizeRefineCover(entry)
			if err != nil {
				return rest, nil, fmt.Errorf("entry %d: %w", j+1, err)
			}
			if seen[p] {
				return rest, nil, fmt.Errorf("entry %d duplicates an earlier path", j+1)
			}
			seen[p] = true
			proposal = append(proposal, p)
		}
		return rest, proposal, nil
	}
	return output, nil, nil
}

func normalizeRefineCover(entry string) (string, error) {
	if !utf8.ValidString(entry) || strings.ContainsFunc(entry, unicode.IsControl) {
		return "", fmt.Errorf("invalid text or control character in path")
	}
	p := strings.ReplaceAll(strings.TrimSpace(entry), `\`, "/")
	for strings.HasPrefix(p, "./") {
		p = strings.TrimLeft(p[2:], "/")
	}
	// Check Windows volume syntax even when spec runs on Unix.
	if path.IsAbs(p) || (len(p) >= 2 && p[1] == ':' && strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", rune(p[0]))) {
		return "", fmt.Errorf("path must be repository-relative")
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return "", fmt.Errorf("parent traversal is not allowed")
		}
	}
	clean := path.Clean(p)
	if clean == "." {
		return "", fmt.Errorf("empty path or repository root")
	}
	if strings.HasSuffix(p, "/") {
		clean += "/" // covers uses a trailing slash to denote a directory
	}
	if clean != strings.TrimSpace(clean) {
		return "", fmt.Errorf("normalized path has surrounding whitespace")
	}
	// These are not round-trippable as single-entry values in frontmatter.
	switch clean {
	case ">", "|", ">-", "|-", ">+", "|+":
		return "", fmt.Errorf("path looks like frontmatter syntax")
	}
	if strings.HasPrefix(clean, "[") && strings.HasSuffix(clean, "]") {
		return "", fmt.Errorf("path looks like frontmatter syntax")
	}
	return clean, nil
}

// Retain even noncanonical existing entries verbatim. Only their comparison
// keys are normalized; they aren't validated, replaced, or deduplicated.
func mergeRefineCovers(existing, proposal []string) []string {
	seen := map[string]bool{}
	for _, p := range existing {
		seen[p] = true
		if clean, err := normalizeRefineCover(p); err == nil {
			seen[clean] = true
		}
	}
	for _, p := range proposal {
		if !seen[p] {
			existing = append(existing, p)
			seen[p] = true
		}
	}
	return existing
}

// Sample names, not contents, from the root and common implementation dirs.
// Separate quotas keep a large source directory from crowding out tests and docs.
func refineFileInventory(root string) string {
	groups := []struct {
		limit int
		paths []string
	}{{limit: 14}, {limit: 8}, {limit: 6}, {limit: 8}} // source, tests, docs, skills/templates
	_ = filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == root {
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		top, base := parts[0], d.Name()
		if d.IsDir() {
			if len(parts) >= 3 || generatedDirs[base] {
				return filepath.SkipDir
			}
			if rel == ".spec" || rel == ".spec/templates" {
				return nil
			}
			if !strings.HasPrefix(base, ".") {
				switch top {
				case "app", "cmd", "docs", "internal", "lib", "pkg", "skills", "src", "templates", "test", "tests", "__tests__":
					return nil
				}
			}
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() || len(rel) > 160 || strings.ContainsAny(rel, `,\`) || strings.HasPrefix(base, ".") {
			return nil
		}
		if _, err := normalizeRefineCover(rel); err != nil {
			return nil
		}
		ext := strings.ToLower(path.Ext(base))
		var group int
		switch {
		case top == "skills" || top == "templates" || strings.HasPrefix(rel, ".spec/templates/"):
			group = 3
		case top == ".spec": // never list repo config or secret files
			return nil
		case top == "docs" || ext == ".md" || ext == ".markdown" || ext == ".rst":
			group = 2
		case top == "test" || top == "tests" || top == "__tests__" || strings.HasPrefix(base, "test_") ||
			strings.Contains(base, "_test.") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec."):
			group = 1
		case ext != "" && !generatedDirs[top]:
			group = 0
		default:
			return nil
		}
		g := &groups[group]
		if len(g.paths) < g.limit {
			g.paths = append(g.paths, rel)
		}
		return nil
	})
	var b strings.Builder
	for _, g := range groups {
		for _, p := range g.paths {
			if b.Len() == 0 {
				b.WriteString("\nImplementation file inventory (sample, not exhaustive):\n")
			}
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	return b.String()
}
