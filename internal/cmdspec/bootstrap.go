package cmdspec

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// generatedDirs are dependency caches and build-output directories that
// bootstrap ignores — vendored manifests like node_modules/*/package.json
// would otherwise flood both the agent prompt and the heuristic spec.
var generatedDirs = map[string]bool{
	"node_modules": true, "bower_components": true, "jspm_packages": true,
	"vendor": true, "Pods": true, "target": true, "dist": true, "build": true,
	"out": true, "coverage": true, "__pycache__": true, "venv": true,
	"site-packages": true,
}

// maxDetectedFiles caps the manifest/doc lists so a monorepo can't produce
// an unbounded "Detected project files" section or an oversized prompt.
const maxDetectedFiles = 50

func CmdBootstrap(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	var features, docs []string
	filepath.Walk(st.Root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && path != st.Root &&
				(strings.HasPrefix(info.Name(), ".") || generatedDirs[info.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(st.Root, path)
		if strings.HasPrefix(rel, repo.SpecDir+string(filepath.Separator)) {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(rel), ".md") {
			if len(docs) < maxDetectedFiles {
				docs = append(docs, filepath.ToSlash(rel))
			}
		}
		switch info.Name() {
		case "go.mod", "package.json", "Cargo.toml", "pyproject.toml", "pom.xml":
			if len(features) < maxDetectedFiles {
				features = append(features, filepath.ToSlash(rel))
			}
		}
		return nil
	})

	title := filepath.Base(st.Root)
	// Rerun semantics: an accepted/implemented project spec means bootstrap
	// is done — no-op. A still-draft/proposed one gets regenerated in place.
	var existing *spec.Spec
	for _, s := range st.Specs() {
		if s.Type() == "project" {
			s := s
			existing = &s
			break
		}
	}
	if existing != nil && (existing.Status() == "accepted" || existing.Status() == "implemented") {
		fmt.Fprintf(out, "Already bootstrapped: %s is %s — left unchanged\n", existing.ID(), existing.Status())
		return nil
	}
	writeResult := func(body, via string) error {
		if existing != nil {
			meta := existing.Meta
			// bootstrap output describes the current system — implemented,
			// not draft (it is living documentation from the start)
			meta["status"] = []string{"implemented"}
			if err := spec.WriteFileAtomic(existing.Path, []byte(spec.DumpFrontmatter(meta, body)), 0o644); err != nil {
				return err
			}
			fmt.Fprintf(out, "Regenerated %s %s\n", existing.Path, via)
			return nil
		}
		s, err := st.Create("project", title, body, nil)
		if err != nil {
			return err
		}
		if err := repo.SetSpecMeta(&s, map[string][]string{"status": {"implemented"}}); err != nil {
			return err
		}
		fmt.Fprintf(out, "Created %s %s\n", s.Path, via)
		return nil
	}

	cfg := config.LoadConfig(st.Root)
	ag, aerr := agent.ResolveFor(cfg, config.DesignAgent)
	if aerr != nil {
		fmt.Fprintln(errOut, "warning:", aerr, "— falling back to heuristic bootstrap")
	}
	if ag != nil {
		var ctx strings.Builder
		fmt.Fprintf(&ctx, "Manifest files: %s\nDocumentation files: %s\n",
			strings.Join(features, ", "), strings.Join(docs, ", "))
		ctx.WriteString(repo.RepoContext(st, 50))
		prompt := fmt.Sprintf(repo.BootstrapPromptFmt, title,
			fmt.Sprintf(repo.ProjectTemplate, title), ctx.String())
		fmt.Fprintf(out, "Bootstrapping project spec via %s…\n", ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			fmt.Fprintln(errOut, "warning:", err, "— falling back to heuristic bootstrap")
		} else {
			body := agent.Body(output)
			if !strings.Contains(body, "# ") {
				fmt.Fprintln(errOut, "warning: agent returned no markdown body — falling back to heuristic bootstrap")
				agent.DumpOutput(errOut, output)
			} else {
				return writeResult(body, "via "+ag.Name)
			}
		}
	}
	var b strings.Builder
	overview := "Bootstrapped from existing repository."
	if r := agent.ReadmeExcerpt(st.Root, 2048); r != "" {
		// first non-heading paragraph of the README
		for _, para := range strings.Split(r, "\n\n") {
			para = strings.TrimSpace(para)
			if para != "" && !strings.HasPrefix(para, "#") {
				overview = para
				break
			}
		}
	}
	fmt.Fprintf(&b, "# %s\n\n## Overview\n\n%s\n\n", title, overview)
	b.WriteString("## Goals\n\n- TODO\n\n## Non-Goals\n\n- TODO\n\n## Requirements\n\n- REQ-001: TODO\n\n## Architecture\n\n")
	if len(features) > 0 {
		b.WriteString("Detected project files:\n\n")
		for _, f := range features {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
	}
	if len(docs) > 0 {
		b.WriteString("\nExisting documentation:\n\n")
		for _, d := range docs {
			fmt.Fprintf(&b, "- `%s`\n", d)
		}
	}
	return writeResult(b.String(), "(heuristic)")
}
