package skills

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/spec"
)

// Description returns the one-line description from a SKILL.md payload,
// truncated for display.
func Description(data string) string {
	meta, _ := spec.ParseFrontmatter(data)
	d, _, _ := strings.Cut(spec.MetaGet(meta, "description", ""), "\n")
	const max = 80
	if len(d) > max {
		d = d[:max-1] + "…"
	}
	return d
}

// LintDir reports how a skill dir falls short of the SKILL.md contract:
// missing file or missing description. name: is display metadata and need
// not match the directory, which remains the identity. Notes, never hard
// failures.
func LintDir(dir string) []string {
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return []string{"no SKILL.md"}
	}
	meta, _ := spec.ParseFrontmatter(string(data))
	var problems []string
	if spec.MetaGet(meta, "description", "") == "" {
		problems = append(problems, "SKILL.md has no description:")
	}
	return problems
}
