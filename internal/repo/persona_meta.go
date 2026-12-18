package repo

import (
	"sort"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repoinfo"
)

// personaMeta is the optional metadata declared at the top of a persona file.
type personaMeta struct {
	AppliesTo []string // stack tags the persona is intended for; empty = any
}

// parsePersonaMeta splits leading metadata from a persona body and returns the
// metadata plus the body with the metadata stripped. Metadata may be YAML
// frontmatter (a leading `---` ... `---` block) or plain leading `key: value`
// lines before the first blank line or heading. Only applies_to (and the alias
// tags) is understood; unknown keys are ignored so existing personas keep
// working. A file with no metadata is returned unchanged.
func parsePersonaMeta(body string) (personaMeta, string) {
	meta := personaMeta{}
	text := strings.TrimLeft(body, "\n")

	if strings.HasPrefix(text, "---") {
		lines := strings.Split(text, "\n")
		if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
			for i := 1; i < len(lines); i++ {
				if strings.TrimSpace(lines[i]) == "---" {
					meta.applyMetaLines(lines[1:i])
					rest := strings.TrimLeft(strings.Join(lines[i+1:], "\n"), "\n")
					return meta, rest
				}
			}
		}
	}

	// Header-line form: contiguous key: value lines at the top, before a blank
	// line or heading.
	lines := strings.Split(text, "\n")
	var header []string
	end := 0
	for ; end < len(lines); end++ {
		line := strings.TrimSpace(lines[end])
		if line == "" {
			break
		}
		if strings.HasPrefix(line, "#") || !strings.Contains(line, ":") {
			break
		}
		header = append(header, line)
	}
	if len(header) > 0 && end < len(lines) {
		meta.applyMetaLines(header)
		rest := strings.TrimLeft(strings.Join(lines[end:], "\n"), "\n")
		return meta, rest
	}
	return meta, body
}

func (m *personaMeta) applyMetaLines(lines []string) {
	for _, line := range lines {
		key, val, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "applies_to", "applies-to", "tags":
			m.AppliesTo = appendUniqueTags(m.AppliesTo, parseTagList(val))
		}
	}
}

// parseTagList accepts `[go, js]` or a comma-separated list and returns
// lower-case, trimmed tags.
func parseTagList(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	var out []string
	for _, part := range strings.Split(v, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.Trim(part, `"'`)))
		if tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

func appendUniqueTags(dst []string, tags []string) []string {
	seen := map[string]bool{}
	for _, t := range dst {
		seen[t] = true
	}
	for _, t := range tags {
		if !seen[t] {
			dst = append(dst, t)
			seen[t] = true
		}
	}
	return dst
}

// PersonaMissing reports whether a configured persona name cannot be loaded.
func PersonaMissing(name string) bool {
	return name != "" && name != "none" && loadPersona(name) == ""
}

// CheckPersona validates the configured persona in a repo: a missing persona
// fails (it silently disabled the role); a persona whose applies_to tags do not
// intersect the repo's detected stack warns. It returns the number of failures.
func CheckPersona(cfg config.Config, root string, out func(format string, a ...any)) int {
	name := cfg.Persona
	if name == "" || name == "none" || LoadRole(root) != "" {
		return 0 // unset, or the project role file wins
	}
	body := loadPersona(name)
	if body == "" {
		out("FAIL  persona %q is configured but %s does not exist — create it with `spec persona new %s`, or clear it with `spec persona use none`\n",
			name, PersonaPath(name), name)
		return 1
	}
	meta, _ := parsePersonaMeta(body)
	if len(meta.AppliesTo) == 0 {
		return 0
	}
	stack := repoinfo.RepoStackTags(root)
	if len(stack) == 0 {
		return 0
	}
	for _, tag := range meta.AppliesTo {
		if stack[tag] {
			return 0
		}
	}
	out("WARN  persona %q applies to [%s] but this repo looks like [%s] — it may be the wrong role for this work\n",
		name, strings.Join(meta.AppliesTo, ", "), strings.Join(sortedTags(stack), ", "))
	return 0
}

func sortedTags(set map[string]bool) []string {
	tags := make([]string, 0, len(set))
	for t := range set {
		tags = append(tags, t)
	}
	sort.Strings(tags)
	return tags
}
