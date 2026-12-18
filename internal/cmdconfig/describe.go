package cmdconfig

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/blindly/spec/internal/buildinfo"
	"github.com/blindly/spec/internal/repoinfo"
)

func CmdDescribe(out, errOut io.Writer) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Repository: %s\n\n", root)

	if archived := firstLine(filepath.Join(root, "ARCHIVED.md")); archived != "" {
		fmt.Fprintf(out, "ARCHIVED: %s\n\n", archived)
	}
	describeVersion(root, out)

	var stack []string
	for _, m := range repoinfo.DetectManifests(root) {
		stack = append(stack, fmt.Sprintf("  %-8s %s (%s)", m.Eco, m.Detail, m.File))
	}
	if len(stack) == 0 {
		fmt.Fprintln(out, "Stack: no known manifests (go.mod, package.json, pyproject.toml, …)")
	} else {
		fmt.Fprintln(out, "Stack:")
		for _, line := range stack {
			fmt.Fprintln(out, line)
		}
	}

	if subs := detectSubManifests(root); len(subs) > 0 {
		fmt.Fprintln(out, "\nSubprojects:")
		for _, s := range subs {
			fmt.Fprintf(out, "  %-14s %s\n", s.name+"/", strings.Join(s.stacks, ", "))
		}
	}

	if content := repoinfo.DetectContent(root); len(content) > 0 {
		fmt.Fprintf(out, "\nContent: %s\n", strings.Join(content, ", "))
	}

	if repoinfo.FileExists(filepath.Join(root, "package.json")) {
		describeJS(root, out)
	}
	if repoinfo.FileExists(filepath.Join(root, "pyproject.toml")) {
		describePython(root, out)
	}

	if tools := detectTools(root); len(tools) > 0 {
		fmt.Fprintf(out, "\nTools: %s\n", strings.Join(tools, ", "))
	}
	return nil
}

// subManifest is one immediate subdirectory holding manifests.
type subManifest struct {
	name   string
	stacks []string // "go: example.com/api", "python: api · fastapi", "rust"
}

// detectSubManifests scans one level deep — the `ls */pyproject.toml`
// signal — for sibling-project dirs and monorepo packages whose stack
// the root manifest doesn't describe. Hidden and vendored dirs skipped.
func detectSubManifests(root string) []subManifest {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []subManifest
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || repoinfo.ContentSkipDirs[e.Name()] {
			continue
		}
		ms := repoinfo.DetectManifests(filepath.Join(root, e.Name()))
		if len(ms) == 0 {
			continue
		}
		var stacks []string
		for _, m := range ms {
			switch {
			case m.Detail == "" || m.Detail == m.Eco:
				stacks = append(stacks, m.Eco)
			case strings.HasPrefix(m.Detail, m.Eco):
				stacks = append(stacks, m.Detail)
			default:
				stacks = append(stacks, m.Eco+": "+m.Detail)
			}
		}
		out = append(out, subManifest{e.Name(), stacks})
	}
	return out
}

// describeJS reports the JS package manager, frameworks, and the
// pnpm-migration health line (reusing migrate.go's audit).
func describeJS(root string, out io.Writer) {
	h, err := readPnpmHealth(root)
	if err == nil {
		pm := h.pm
		if pm == "" {
			pm = repoinfo.InferPM(root)
		}
		fmt.Fprintf(out, "  %-8s %s\n", "pm", pm)

		health := []string{}
		if h.blocked {
			health = append(health, "npm blocked")
		} else {
			health = append(health, "npm NOT blocked")
		}
		switch h.lockState {
		case "ok":
			health = append(health, "lockfile ok")
		case "stale":
			health = append(health, "lockfile stale (missing: "+strings.Join(h.missing, ", ")+")")
		default:
			health = append(health, "no pnpm-lock.yaml")
		}
		health = append(health, "node_modules: "+h.nm)
		fmt.Fprintf(out, "  %-8s %s\n", "health", strings.Join(health, " · "))
		if issues, err := pnpmAudit(root); err == nil && len(issues) > 0 {
			fmt.Fprintf(out, "  %-8s %s → spec migrate pnpm\n", "needs", strings.Join(issues, ", "))
		}
	}
	if fw := repoinfo.JsFrameworks(root); len(fw) > 0 {
		fmt.Fprintf(out, "  %-8s %s\n", "fw", strings.Join(fw, ", "))
	}
}

var toolFiles = []struct{ file, label string }{
	{"Dockerfile", "Dockerfile"},
	{"docker-compose.yml", "docker-compose"},
	{"docker-compose.yaml", "docker-compose"},
	{"compose.yml", "compose"},
	{"compose.yaml", "compose"},
	{"Makefile", "Makefile"},
	{"Taskfile.yml", "Taskfile"},
	{"Taskfile.yaml", "Taskfile"},
	{"Procfile", "Procfile"},
	{"netlify.toml", "netlify"},
	{"vercel.json", "vercel"},
	{"fly.toml", "fly"},
	{"wrangler.toml", "wrangler"},
	{".tasks.env", ".tasks.env"},
	{"MIGRATIONS", "MIGRATIONS"},
}

func detectTools(root string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range toolFiles {
		if repoinfo.FileExists(filepath.Join(root, t.file)) && !seen[t.label] {
			seen[t.label] = true
			out = append(out, t.label)
		}
	}
	if dirExists(filepath.Join(root, ".github", "workflows")) {
		out = append(out, "github-actions")
	}
	if dirExists(filepath.Join(root, ".devcontainer")) {
		out = append(out, "devcontainer")
	}
	return out
}

func firstLine(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(data), "\n") {
		if s := strings.TrimSpace(l); s != "" {
			return s
		}
	}
	return ""
}

// describePython reports the python package manager, venv state, and
// the [tool.*] sections pyproject declares — the python counterpart
// to describeJS.
func describePython(root string, out io.Writer) {
	pm := "pip"
	for _, lock := range []struct{ file, pm string }{
		{"uv.lock", "uv"}, {"poetry.lock", "poetry"},
		{"Pipfile.lock", "pipenv"}, {"Pipfile", "pipenv"},
	} {
		if repoinfo.FileExists(filepath.Join(root, lock.file)) {
			pm = lock.pm + " (" + lock.file + ")"
			break
		}
	}
	if pm == "pip" {
		if tools := pyprojectTools(root); tools["uv"] {
			pm = "uv ([tool.uv])"
		} else if tools["poetry"] {
			pm = "poetry ([tool.poetry])"
		}
	}
	fmt.Fprintf(out, "  %-8s %s\n", "pm", pm)

	if dirExists(filepath.Join(root, ".venv")) {
		fmt.Fprintf(out, "  %-8s %s\n", "venv", ".venv present")
	}
	if tools := pyprojectToolNames(root); len(tools) > 0 {
		fmt.Fprintf(out, "  %-8s %s\n", "tools", strings.Join(tools, ", "))
	}
}

// pyprojectTools returns the [tool.X] section names present.
var pyprojectToolRe = regexp.MustCompile(`(?m)^\[tool\.([\w.-]+)`)

func pyprojectTools(root string) map[string]bool {
	data, err := os.ReadFile(filepath.Join(root, "pyproject.toml"))
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, m := range pyprojectToolRe.FindAllSubmatch(data, -1) {
		name := strings.ToLower(string(m[1]))
		if i := strings.Index(name, "."); i >= 0 {
			name = name[:i] // [tool.pytest.ini_options] → pytest
		}
		out[name] = true
	}
	return out
}

func pyprojectToolNames(root string) []string {
	all := pyprojectTools(root)
	var out []string
	// Report the recognizable tools in a stable order, not raw sections.
	for _, name := range []string{"uv", "poetry", "hatch", "setuptools", "ruff", "black", "isort", "mypy", "pyright", "pytest", "coverage", "bandit", "pylint"} {
		if all[name] {
			out = append(out, name)
		}
	}
	return out
}

// describeVersion translates the VERSION stamp — <major>.<yy>.<mm>-
// build-<ddhhmm> — into the timestamp it encodes ("last updated").
// Non-conforming or missing VERSION files are quiet: raw content if
// unparsable, nothing at all if absent.
func describeVersion(root string, out io.Writer) {
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return
	}
	raw := strings.TrimSpace(string(data))
	m := buildinfo.StampPattern.FindStringSubmatch(raw)
	if m == nil || m[2] == "" || m[4] == "" || len(m[4]) != 6 {
		fmt.Fprintf(out, "VERSION: %s\n\n", raw)
		return
	}
	yy, mm := buildinfo.Atoi(m[2]), buildinfo.Atoi(m[3])
	ds := m[4]
	day, hour, min := buildinfo.Atoi(ds[:2]), buildinfo.Atoi(ds[2:4]), buildinfo.Atoi(ds[4:6])
	fmt.Fprintf(out, "VERSION: %s (last updated %d-%02d-%02d %02d:%02d)\n\n",
		raw, 2000+yy, mm, day, hour, min)
}
