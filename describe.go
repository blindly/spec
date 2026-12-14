package main

// spec describe — detect and report the repo's stack: manifests,
// package manager, frameworks, tooling. Runs on cwd like spec migrate —
// a repo shouldn't need .spec/ to be described. Ports inv status's
// project-type detection and adds the framework layer it never had.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func cmdDescribe(out, errOut io.Writer) error {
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
	for _, m := range detectManifests(root) {
		stack = append(stack, fmt.Sprintf("  %-8s %s (%s)", m.eco, m.detail, m.file))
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

	if content := detectContent(root); len(content) > 0 {
		fmt.Fprintf(out, "\nContent: %s\n", strings.Join(content, ", "))
	}

	if fileExists(filepath.Join(root, "package.json")) {
		describeJS(root, out)
	}
	if fileExists(filepath.Join(root, "pyproject.toml")) {
		describePython(root, out)
	}

	if tools := detectTools(root); len(tools) > 0 {
		fmt.Fprintf(out, "\nTools: %s\n", strings.Join(tools, ", "))
	}
	return nil
}

type manifest struct{ file, eco, detail string }

func detectManifests(root string) []manifest {
	var out []manifest
	if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
		detail := "go"
		if m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindSubmatch(data); m != nil {
			detail = string(m[1])
		}
		out = append(out, manifest{"go.mod", "go", detail})
	}
	if fileExists(filepath.Join(root, "package.json")) {
		detail := ""
		var p struct{ Name, Type string }
		if data, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil {
			json.Unmarshal(data, &p)
		}
		if p.Name != "" {
			detail = p.Name
		}
		if p.Type != "" {
			if detail != "" {
				detail += " · "
			}
			detail += "type " + p.Type
		}
		out = append(out, manifest{"package.json", "js", detail})
	}
	if pages, _ := filepath.Glob(filepath.Join(root, "*.orbit")); len(pages) > 0 {
		var names []string
		for _, p := range pages {
			names = append(names, filepath.Base(p))
		}
		out = append(out, manifest{"*.orbit", "orbit", fmt.Sprintf("%d page(s): %s", len(names), strings.Join(names, ", "))})
	}
	if fileExists(filepath.Join(root, "pyproject.toml")) {
		detail := "python"
		if data, err := os.ReadFile(filepath.Join(root, "pyproject.toml")); err == nil {
			if m := regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`).FindSubmatch(data); m != nil {
				detail = string(m[1])
			}
		}
		if fw := pythonFrameworks(root); len(fw) > 0 {
			detail += " · " + strings.Join(fw, ", ")
		}
		out = append(out, manifest{"pyproject.toml", "python", detail})
	} else if fileExists(filepath.Join(root, "requirements.txt")) {
		out = append(out, manifest{"requirements.txt", "python", "python"})
	}
	for _, m := range []manifest{
		{"Cargo.toml", "rust", "rust"},
		{"composer.json", "php", "php"},
		{"pom.xml", "java", "java"},
		{"build.gradle", "java", "java (gradle)"},
		{"Gemfile", "ruby", "ruby"},
		{"mix.exs", "elixir", "elixir"},
		{"deno.json", "deno", "deno"},
		{"deno.jsonc", "deno", "deno"},
	} {
		if fileExists(filepath.Join(root, m.file)) {
			out = append(out, m)
		}
	}
	return out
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
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || contentSkipDirs[e.Name()] {
			continue
		}
		ms := detectManifests(filepath.Join(root, e.Name()))
		if len(ms) == 0 {
			continue
		}
		var stacks []string
		for _, m := range ms {
			switch {
			case m.detail == "" || m.detail == m.eco:
				stacks = append(stacks, m.eco)
			case strings.HasPrefix(m.detail, m.eco):
				stacks = append(stacks, m.detail)
			default:
				stacks = append(stacks, m.eco+": "+m.detail)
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
			pm = inferPM(root)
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
	if fw := jsFrameworks(root); len(fw) > 0 {
		fmt.Fprintf(out, "  %-8s %s\n", "fw", strings.Join(fw, ", "))
	}
}

func inferPM(root string) string {
	for _, lock := range []struct{ file, pm string }{
		{"bun.lock", "bun"}, {"bun.lockb", "bun"},
		{"pnpm-lock.yaml", "pnpm"},
		{"yarn.lock", "yarn"},
		{"package-lock.json", "npm"},
	} {
		if fileExists(filepath.Join(root, lock.file)) {
			return lock.pm + " (" + lock.file + ")"
		}
	}
	return "unknown (no lockfile)"
}

// jsFrameworks detects frameworks from package.json deps ∪ config files.
// Order matters — sveltekit before svelte (a sveltekit repo has both deps).
var jsFrameworkTable = []struct {
	name  string
	deps  []string // package.json dep names
	globs []string // config-file globs at repo root
}{
	{"sveltekit", []string{"@sveltejs/kit"}, []string{"svelte.config.*"}},
	{"svelte", []string{"svelte"}, nil},
	{"astro", []string{"astro"}, []string{"astro.config.*"}},
	{"next", []string{"next"}, []string{"next.config.*"}},
	{"nuxt", []string{"nuxt"}, []string{"nuxt.config.*"}},
	{"remix", []string{"@remix-run/react"}, nil},
	{"vite", []string{"vite"}, []string{"vite.config.*"}},
	{"react", []string{"react"}, nil},
	{"vue", []string{"vue"}, nil},
	{"angular", []string{"@angular/core"}, []string{"angular.json"}},
	{"solid", []string{"solid-js"}, nil},
	{"qwik", []string{"@builder.io/qwik"}, nil},
	{"tailwind", []string{"tailwindcss"}, []string{"tailwind.config.*"}},
	{"playwright", []string{"@playwright/test", "playwright"}, []string{"playwright.config.*"}},
	{"vitest", []string{"vitest"}, nil},
	{"biome", []string{"@biomejs/biome"}, []string{"biome.json"}},
	{"express", []string{"express"}, nil},
	{"hono", []string{"hono"}, nil},
}

func jsFrameworks(root string) []string {
	pkg, err := readPkg(root)
	if err != nil {
		return nil
	}
	deps := map[string]bool{}
	for _, k := range []string{"dependencies", "devDependencies"} {
		if d, ok := pkg[k].(map[string]any); ok {
			for name := range d {
				deps[name] = true
			}
		}
	}
	var out []string
	for _, fw := range jsFrameworkTable {
		hit := false
		for _, dep := range fw.deps {
			if deps[dep] {
				hit = true
				break
			}
		}
		if !hit {
			for _, glob := range fw.globs {
				if matches, _ := filepath.Glob(filepath.Join(root, glob)); len(matches) > 0 {
					hit = true
					break
				}
			}
		}
		if hit {
			out = append(out, fw.name)
		}
	}
	return out
}

func pythonFrameworks(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "pyproject.toml"))
	if err != nil {
		return nil
	}
	content := strings.ToLower(string(data))
	var out []string
	for _, fw := range []string{"django", "flask", "fastapi", "uvicorn"} {
		if strings.Contains(content, fw) {
			out = append(out, fw)
		}
	}
	return out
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
		if fileExists(filepath.Join(root, t.file)) && !seen[t.label] {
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

// detectContent counts notable content file types — the signal for
// repos with no manifest (static sites, orbit apps, notebooks).
var contentExts = []struct{ ext, label string }{
	{".html", ".html"},
	{".ipynb", ".ipynb"},
	{".sql", ".sql"},
	{".graphql", ".graphql"},
}

// Same vendored-dir exclusions as inv audit — node_modules etc. hold
// manifests and html that aren't the repo's content.
var contentSkipDirs = map[string]bool{
	"node_modules": true, ".git": true, "dist": true, "vendor": true,
	".venv": true, ".netlify": true, ".next": true, ".yarn": true,
	".turbo": true, ".spec": true, "target": true, "build": true,
}

func detectContent(root string) []string {
	counts := map[string]int{}
	walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && contentSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		for _, c := range contentExts {
			if strings.HasSuffix(d.Name(), c.ext) {
				counts[c.label]++
			}
		}
		return nil
	})
	if walkErr != nil {
		return nil
	}
	var out []string
	for _, c := range contentExts {
		if n := counts[c.label]; n > 0 {
			out = append(out, fmt.Sprintf("%d %s", n, c.label))
		}
	}
	return out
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
		if fileExists(filepath.Join(root, lock.file)) {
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
	m := versionRe.FindStringSubmatch(raw)
	if m == nil || m[2] == "" || m[4] == "" || len(m[4]) != 6 {
		fmt.Fprintf(out, "VERSION: %s\n\n", raw)
		return
	}
	yy, mm := atoi(m[2]), atoi(m[3])
	ds := m[4]
	day, hour, min := atoi(ds[:2]), atoi(ds[2:4]), atoi(ds[4:6])
	fmt.Fprintf(out, "VERSION: %s (last updated %d-%02d-%02d %02d:%02d)\n\n",
		raw, 2000+yy, mm, day, hour, min)
}

// repoStackTags returns a best-effort, lower-case set of stack tags for the
// repo, reusing the describe detection. Empty means "unknown" — callers treat
// that as "skip applicability checks".
func repoStackTags(root string) map[string]bool {
	tags := map[string]bool{}
	add := func(ts ...string) {
		for _, t := range ts {
			if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
				tags[t] = true
			}
		}
	}
	for _, m := range detectManifests(root) {
		add(m.eco)
	}
	for _, fw := range jsFrameworks(root) {
		add(fw)
	}
	switch pm := repoPMPinned(root); {
	case strings.HasPrefix(pm, "pnpm"):
		add("pnpm")
	case strings.HasPrefix(pm, "yarn"):
		add("yarn")
	case strings.HasPrefix(pm, "bun"):
		add("bun")
	case strings.HasPrefix(pm, "npm"):
		add("npm")
	}
	if fileExists(filepath.Join(root, "package.json")) {
		add("js", "node")
	}
	if pages, _ := filepath.Glob(filepath.Join(root, "*.orbit")); len(pages) > 0 {
		add("orbit")
	}
	if detectContentTags(root)["html"] {
		add("html")
	}
	return tags
}

// detectContentTags is a small helper over detectContent for tag matching.
func detectContentTags(root string) map[string]bool {
	tags := map[string]bool{}
	for _, c := range detectContent(root) {
		// entries look like "3 .html"
		if i := strings.LastIndex(c, " "); i >= 0 {
			tags[strings.TrimPrefix(c[i+1:], ".")] = true
		}
	}
	return tags
}
