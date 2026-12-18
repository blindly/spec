package spec

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Spec is an in-memory spec document: its path, parsed frontmatter, body,
// and whether it lives under the archive tree.
type Spec struct {
	Path     string
	Meta     map[string][]string
	Body     string
	Archived bool // file lives under specs/archive/ (set by Store.Specs)
}

func (s Spec) ID() string {
	return MetaGet(s.Meta, "id", strings.TrimSuffix(filepath.Base(s.Path), ".md"))
}
func (s Spec) Title() string { return MetaGet(s.Meta, "title", s.ID()) }

// Type returns the frontmatter type, falling back to the parent directory
// name (features→feature, adr→adr, imported→imported, project→project).
func (s Spec) Type() string {
	if t := MetaGet(s.Meta, "type", ""); t != "" {
		return t
	}
	switch filepath.Base(filepath.Dir(s.Path)) {
	case "features":
		return "feature"
	case "tasks":
		return "task"
	case "inbox":
		return "idea"
	case "adr", "project", "imported":
		return filepath.Base(filepath.Dir(s.Path))
	}
	return ""
}
func (s Spec) Status() string { return MetaGet(s.Meta, "status", InitialStatus(s.Type())) }

// IsDeferred reports whether s is parked without changing lifecycle status.
func (s Spec) IsDeferred() bool {
	switch strings.ToLower(MetaGet(s.Meta, "deferred", "")) {
	case "true", "yes", "1":
		return true
	}
	return false
}

// IsIdea reports whether s is an untyped inbox idea.
func (s Spec) IsIdea() bool { return s.Type() == "idea" }

// IsCompletedTask reports whether s is an implemented task.
func (s Spec) IsCompletedTask() bool { return s.Type() == "task" && s.Status() == "implemented" }

// Field returns the frontmatter values for key, or nil when absent.
func (s Spec) Field(k string) []string {
	if s.Meta[k] == nil {
		return nil
	}
	return s.Meta[k]
}

// Sections returns the "## " headings in the body, ignoring fenced blocks.
func (s Spec) Sections() []string {
	var out []string
	var fence markdownFence
	for _, line := range strings.Split(s.Body, "\n") {
		if !fence.contains(line) && strings.HasPrefix(line, "## ") {
			out = append(out, strings.TrimSpace(line[3:]))
		}
	}
	return out
}

// InitialStatus is the status a new spec of the given type starts with.
func InitialStatus(specType string) string {
	if specType == "idea" {
		return "new"
	}
	return "draft"
}

// markdownFence tracks the opening delimiter while scanning Markdown lines.
type markdownFence string

// contains reports whether the line is a fence delimiter or fenced content.
func (f *markdownFence) contains(line string) bool {
	line = strings.TrimSpace(line)
	if *f != "" {
		if strings.HasPrefix(line, string(*f)) && strings.Trim(line, string((*f)[0])) == "" {
			*f = ""
		}
		return true
	}
	if !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
		return false
	}
	delimiter := string(line[0])
	info := strings.TrimLeft(line, delimiter)
	if delimiter == "`" && strings.Contains(info, delimiter) {
		return false
	}
	*f = markdownFence(line[:len(line)-len(info)])
	return true
}

var nonAlphanum = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify lowercases a title and joins word runs with single dashes.
func Slugify(title string) string {
	slug := strings.Trim(nonAlphanum.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if slug == "" {
		return "untitled"
	}
	return slug
}
