package repoinfo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type manifest struct{ File, Eco, Detail string }

func DetectManifests(root string) []manifest {
	var out []manifest
	if data, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
		detail := "go"
		if m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindSubmatch(data); m != nil {
			detail = string(m[1])
		}
		out = append(out, manifest{"go.mod", "go", detail})
	}
	if FileExists(filepath.Join(root, "package.json")) {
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
	if FileExists(filepath.Join(root, "pyproject.toml")) {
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
	} else if FileExists(filepath.Join(root, "requirements.txt")) {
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
		if FileExists(filepath.Join(root, m.File)) {
			out = append(out, m)
		}
	}
	return out
}

func InferPM(root string) string {
	for _, lock := range []struct{ file, pm string }{
		{"bun.lock", "bun"}, {"bun.lockb", "bun"},
		{"pnpm-lock.yaml", "pnpm"},
		{"yarn.lock", "yarn"},
		{"package-lock.json", "npm"},
	} {
		if FileExists(filepath.Join(root, lock.file)) {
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

func JsFrameworks(root string) []string {
	pkg, err := ReadPkg(root)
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
var ContentSkipDirs = map[string]bool{
	"node_modules": true, ".git": true, "dist": true, "vendor": true,
	".venv": true, ".netlify": true, ".next": true, ".yarn": true,
	".turbo": true, ".spec": true, "target": true, "build": true,
}

func DetectContent(root string) []string {
	counts := map[string]int{}
	walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && ContentSkipDirs[d.Name()] {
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

// RepoStackTags returns a best-effort, lower-case set of stack tags for the
// repo, reusing the describe detection. Empty means "unknown" — callers treat
// that as "skip applicability checks".
func RepoStackTags(root string) map[string]bool {
	tags := map[string]bool{}
	add := func(ts ...string) {
		for _, t := range ts {
			if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
				tags[t] = true
			}
		}
	}
	for _, m := range DetectManifests(root) {
		add(m.Eco)
	}
	for _, fw := range JsFrameworks(root) {
		add(fw)
	}
	switch pm := RepoPMPinned(root); {
	case strings.HasPrefix(pm, "pnpm"):
		add("pnpm")
	case strings.HasPrefix(pm, "yarn"):
		add("yarn")
	case strings.HasPrefix(pm, "bun"):
		add("bun")
	case strings.HasPrefix(pm, "npm"):
		add("npm")
	}
	if FileExists(filepath.Join(root, "package.json")) {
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
	for _, c := range DetectContent(root) {
		// entries look like "3 .html"
		if i := strings.LastIndex(c, " "); i >= 0 {
			tags[strings.TrimPrefix(c[i+1:], ".")] = true
		}
	}
	return tags
}
