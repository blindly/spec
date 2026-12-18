package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	clipkg "github.com/blindly/spec/internal/cli"
)

func mustStore() (Store, error) {
	root, err := findRoot(".")
	if err != nil {
		return Store{}, err
	}
	return Store{Root: root}, nil
}

func cmdInit(out, errOut io.Writer) error {
	return cmdInitArgs(out, errOut, nil)
}

// initOptions controls the preset-aware init path (FEAT-115).
type initOptions struct {
	Preset       string
	IncludeRisky bool
	Force        bool
}

// cmdInitArgs parses `spec init [--preset name] [--include-risky] [--force]`
// and initializes the repository. The no-flag path is identical to plain init.
func cmdInitArgs(out, errOut io.Writer, args []string) error {
	var opts initOptions
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--preset":
			if i+1 >= len(args) {
				root, _ := findRoot(".")
				return listPresets(out, root)
			}
			if strings.HasPrefix(args[i+1], "-") {
				return fmt.Errorf("--preset needs a name (bare --preset lists presets)")
			}
			i++
			opts.Preset = args[i]
		case strings.HasPrefix(a, "--preset="):
			opts.Preset = strings.TrimPrefix(a, "--preset=")
		case a == "--include-risky":
			opts.IncludeRisky = true
		case a == "--force":
			opts.Force = true
		case a == "-h" || a == "--help":
			return fmt.Errorf("usage: spec init [--preset <name> [--include-risky] [--force]]")
		default:
			return fmt.Errorf("unknown argument %q (usage: spec init [--preset <name>])", a)
		}
	}
	if opts.Preset == "" && (opts.IncludeRisky || opts.Force) {
		return fmt.Errorf("--include-risky and --force apply only with --preset")
	}
	return initRepo(out, errOut, opts)
}

func initRepo(out, errOut io.Writer, opts initOptions) error {
	for _, dir := range []string{
		configDir,
		filepath.Join(specDir, "project"),
		filepath.Join(specDir, "features"),
		filepath.Join(specDir, "adr"),
		filepath.Join(specDir, "imported"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	config := filepath.Join(configDir, "config.yml")
	if _, err := os.Stat(config); os.IsNotExist(err) {
		if err := os.WriteFile(config, []byte(repoConfigTemplate), 0o644); err != nil {
			return err
		}
	}
	facts := filepath.Join(configDir, "facts.yml")
	if _, err := os.Stat(facts); os.IsNotExist(err) {
		seed := `# Definite project facts — referenced in specs as {fact:key}
# domain: exemplo.pt
# phone: "+351 210 000 000"
# company_name: Empresa Lda
`
		if err := os.WriteFile(facts, []byte(seed), 0o644); err != nil {
			return err
		}
	}
	if err := ensureAgentPointers(".", io.Discard); err != nil {
		return err
	}
	if opts.Preset != "" {
		if err := applyInitPreset(out, opts); err != nil {
			return err
		}
	}
	// Install the repo-scope skill set into the repo's agent skill dirs;
	// sync also ensures .gitignore covers those generated dirs. Managed
	// operational skills are global: seed/update their managed library copies
	// and user-level installs without duplicating them into the repo.
	st := Store{Root: "."}
	cfg := loadConfig(".")
	targets := skillTargets(cfg)
	if _, err := syncSkills(st, cfg, targets, false, false, true, out); err != nil {
		return err
	}
	if err := cmdSkillGlobal(out, errOut, "sync", "", false, true); err != nil {
		return err
	}
	fmt.Fprintln(out, "Initialized spec repository.")
	return nil
}

// ensureAgentPointers seeds agent instructions and refreshes the managed guide.
func ensureAgentPointers(root string, out io.Writer) error {
	agentsPath := filepath.Join(root, "AGENTS.md")
	changed, err := syncSpecGuide(agentsPath)
	if err != nil {
		return err
	}
	if changed {
		fmt.Fprintln(out, "updated", agentsPath)
	}

	claudePath := filepath.Join(root, "CLAUDE.md")
	if _, err := os.Lstat(claudePath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := writeFileAtomic(claudePath, []byte(claudeTemplate), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "created", claudePath)
	return nil
}

func syncSpecGuide(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		err = writeFileAtomic(path, []byte(agentsTemplate), 0o644)
		return err == nil, err
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s: expected a regular file to sync the spec creation guide", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	content := string(raw)
	start, end := strings.Index(content, specGuideStart), strings.Index(content, specGuideEnd)
	var updated string
	switch {
	case start < 0 && end < 0:
		// Adopt an exact copy of the guide from the earlier starter text.
		guide := strings.TrimSuffix(strings.TrimPrefix(specGuideBlock, specGuideStart+"\n"), specGuideEnd+"\n")
		if strings.Count(content, guide) == 1 {
			updated = strings.Replace(content, guide, specGuideBlock, 1)
		} else {
			updated = content
			if updated != "" {
				if !strings.HasSuffix(updated, "\n") {
					updated += "\n"
				}
				if !strings.HasSuffix(updated, "\n\n") {
					updated += "\n"
				}
			}
			updated += specGuideBlock
		}
	case start >= 0 && end > start && strings.Count(content, specGuideStart) == 1 && strings.Count(content, specGuideEnd) == 1:
		updated = content[:start] + strings.TrimSuffix(specGuideBlock, "\n") + content[end+len(specGuideEnd):]
	default:
		return false, fmt.Errorf("%s: malformed spec creation guide markers", path)
	}
	if updated == content {
		return false, nil
	}
	err = writeFileAtomic(path, []byte(updated), info.Mode().Perm())
	return err == nil, err
}

// ensureGitignore adds anchored entries for generated skills and secret facts.
func ensureGitignore(root string, targets []string) error {
	path := filepath.Join(root, ".gitignore")
	data, _ := os.ReadFile(path)
	have := map[string]bool{}
	secretIgnored := false
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		switch l {
		case "/" + secretsFile:
			secretIgnored = true
		case "!/" + secretsFile, "!" + secretsFile:
			secretIgnored = false
		}
		have[l] = true
		have["/"+strings.Trim(l, "/")] = true
		have["/"+strings.Trim(l, "/")+"/"] = true
	}
	var lines []string
	if trimmed := strings.TrimRight(string(data), "\n"); trimmed != "" {
		lines = append(lines, strings.Split(trimmed, "\n")...)
		lines = append(lines, "")
	}
	var add []string
	for _, t := range targets {
		entry := "/" + filepath.ToSlash(t) + "/"
		if !have[entry] {
			add = append(add, entry)
		}
	}
	if len(add) > 0 {
		lines = append(lines, "# spec skill install targets (generated by spec sync)")
		lines = append(lines, add...)
	}
	if secretIgnored {
		// A later Git pattern can override the explicit rule.
		cmd := exec.Command("git", "check-ignore", "-q", "--no-index", "--", secretsFile)
		cmd.Dir = root
		if err, ok := cmd.Run().(*exec.ExitError); ok && err.ExitCode() == 1 {
			secretIgnored = false
		}
	}
	if !secretIgnored {
		lines = append(lines, "/"+secretsFile)
	} else if len(add) == 0 {
		return nil
	}
	return writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func cmdNew(out, errOut io.Writer, specType, title string) error {
	return cmdNewWithKind(out, errOut, specType, title, "")
}

func cmdNewWithKind(out, errOut io.Writer, specType, title, kind string) error {
	if !validTypes[specType] {
		return fmt.Errorf("unknown spec type %q (want project|feature|task|adr|idea)", specType)
	}
	var extra map[string][]string
	if specType == "task" {
		if kind == "" {
			kind = "chore"
		}
		if !validTaskKinds[kind] {
			return fmt.Errorf("unknown task kind %q (want bug|refactor|migration|investigation|chore)", kind)
		}
		extra = map[string][]string{"kind": {kind}}
	} else if kind != "" {
		return fmt.Errorf("--kind only applies to task specs")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	body, _, err := specTemplate(st.Root, specType, title)
	if err != nil {
		return err
	}
	s, err := st.Create(specType, title, body, extra)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Created", s.Path)
	if specType == "feature" {
		fmt.Fprintf(out, "Before apply with spec-ready, use spec refine %s or add covers: paths for the expected implementation surface.\n", s.ID())
	}
	return nil
}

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

func cmdBootstrap(out, errOut io.Writer) error {
	st, err := mustStore()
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
		if strings.HasPrefix(rel, specDir+string(filepath.Separator)) {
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
	var existing *Spec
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
			if err := writeFileAtomic(existing.Path, []byte(dumpFrontmatter(meta, body)), 0o644); err != nil {
				return err
			}
			fmt.Fprintf(out, "Regenerated %s %s\n", existing.Path, via)
			return nil
		}
		s, err := st.Create("project", title, body, nil)
		if err != nil {
			return err
		}
		if err := setSpecMeta(&s, map[string][]string{"status": {"implemented"}}); err != nil {
			return err
		}
		fmt.Fprintf(out, "Created %s %s\n", s.Path, via)
		return nil
	}

	cfg := loadConfig(st.Root)
	ag, aerr := resolveAgentFor(cfg, designAgent)
	if aerr != nil {
		fmt.Fprintln(errOut, "warning:", aerr, "— falling back to heuristic bootstrap")
	}
	if ag != nil {
		var ctx strings.Builder
		fmt.Fprintf(&ctx, "Manifest files: %s\nDocumentation files: %s\n",
			strings.Join(features, ", "), strings.Join(docs, ", "))
		ctx.WriteString(repoContext(st, 50))
		prompt := fmt.Sprintf(bootstrapPromptFmt, title,
			fmt.Sprintf(projectTemplate, title), ctx.String())
		fmt.Fprintf(out, "Bootstrapping project spec via %s…\n", ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			fmt.Fprintln(errOut, "warning:", err, "— falling back to heuristic bootstrap")
		} else {
			body := bodyFromAgentOutput(output)
			if !strings.Contains(body, "# ") {
				fmt.Fprintln(errOut, "warning: agent returned no markdown body — falling back to heuristic bootstrap")
				dumpAgentOutput(errOut, output)
			} else {
				return writeResult(body, "via "+ag.Name)
			}
		}
	}
	var b strings.Builder
	overview := "Bootstrapped from existing repository."
	if r := readmeExcerpt(st.Root, 2048); r != "" {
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

func cmdRefine(out, errOut io.Writer, id string) error {
	return refine(out, errOut, id, false)
}

// refine improves a spec's body via the agent. Ideas take their own path
// (refineIdea): they always get a type suggestion, which is recorded.
func refine(out, errOut io.Writer, id string, force bool) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	s := st.Get(id)
	if s == nil {
		return fmt.Errorf("no spec with id %s", id)
	}
	cfg := loadConfig(st.Root)
	ag, err := resolveAgentFor(cfg, designAgent)
	if err != nil {
		return err
	}
	if s.IsIdea() {
		return refineIdea(out, errOut, st, cfg, ag, s, force)
	}
	if ag == nil {
		return fmt.Errorf("refine requires an LLM agent (none configured; set agent/agent_cmd in .spec/config.yml)")
	}
	withCoverage := refinesCoverage(cfg, *s)
	prompt := buildRefinePrompt(st, cfg, *s)
	fmt.Fprintf(out, "Refining %s via %s…\n", s.ID(), ag.Name)
	output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
	if err != nil {
		return err
	}
	var proposed []string
	var proposalErr error
	if s.Type() == "feature" {
		output, proposed, proposalErr = extractCoverageProposal(output)
	}
	output, suggested, reason := extractTypeSuggestion(output, s.Type())
	body := bodyFromAgentOutput(output)
	if !strings.Contains(body, "# ") {
		dumpAgentOutput(errOut, output)
		return fmt.Errorf("agent returned no markdown body — spec left unchanged")
	}
	if withCoverage && len(proposed) > 0 {
		s.Meta["covers"] = mergeRefineCovers(s.Field("covers"), proposed)
	}
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(s.Meta, body)), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "Refined", s.Path, "via", ag.Name)
	if withCoverage {
		if proposalErr != nil {
			fmt.Fprintf(errOut, "warning: %s ignored malformed SPEC-COVERS proposal: %v\n", s.ID(), proposalErr)
		}
		if len(s.Field("covers")) == 0 {
			fmt.Fprintf(errOut, "warning: %s still has no coverage; the spec-ready gate, when enabled, will block apply until covers: lists the expected implementation paths\n", s.ID())
		}
	}
	if suggested != "" {
		fmt.Fprintf(errOut, "warning: %s may be the wrong type (is %s, agent suggests %s)", s.ID(), s.Type(), suggested)
		if reason != "" {
			fmt.Fprintf(errOut, " — %s", reason)
		}
		fmt.Fprintf(errOut, "\n  type not changed; to switch, create it as: spec new %s %q\n", suggested, s.Title())
	}
	return nil
}

func buildRefinePrompt(st Store, cfg Config, s Spec) string {
	repo := repoContext(st, 50)
	if index := patternIndex(st.Root); index != "" {
		repo += fmt.Sprintf("## Project pattern index (.spec/patterns/README.md)\n\n%s\n\nIf an indexed pattern is relevant to this spec's domain, read the pattern file under .spec/patterns/ when your environment permits, and align the spec's requirements and design with it — cite the pattern or flag the conflict rather than contradicting it silently.\n\n", index)
	}
	coverageRules := ""
	if refinesCoverage(cfg, s) {
		repo += refineFileInventory(st.Root)
		coverageRules = coverageRefineInstructions
	}
	// Pin the prompt to the effective template's required sections so the
	// agent preserves repo-defined headings instead of drifting back to the
	// built-in format (TASK-035).
	sections := "none"
	if required := requiredSectionsFor(st.Root, s.Type()); len(required) > 0 {
		sections = strings.Join(required, ", ")
	}
	return fmt.Sprintf(refinePromptFmt, s.Type(), s.ID(), s.Title(), s.Body, sections, s.Type(), coverageRules, repo)
}

// cmdList prints one aligned line per spec — id, type, status, title, and
// repo-relative path — so users can find an id for spec edit or a path for
// $EDITOR. --paths prints paths only (for xargs/scripts); --all includes
// archived specs, which default views hide (REQ-011).
func cmdList(out, errOut io.Writer, args []string) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	return clipkg.List(st, out, errOut, args)
}

func cmdEdit(out, errOut io.Writer, id string) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	s := st.Get(id)
	if s == nil {
		return fmt.Errorf("no spec with id %s", id)
	}
	cfg := loadConfig(st.Root)
	fmt.Fprintf(out, "Opening %s with %s\n", s.Path, cfg.EditorCommand())
	cmd := exec.Command(cfg.EditorCommand(), s.Path)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdConfig(out, errOut io.Writer, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "init":
			target := "global"
			force := false
			for _, a := range args[1:] {
				switch a {
				case "global", "repo":
					target = a
				case "--force":
					force = true
				default:
					return fmt.Errorf("usage: spec config init [global|repo] [--force]")
				}
			}
			var path string
			var err error
			if target == "repo" {
				st, serr := mustStore()
				if serr != nil {
					return serr
				}
				path, err = initRepoConfig(st.Root, force)
			} else {
				path, err = initGlobalConfig(force)
			}
			if err != nil {
				return err
			}
			fmt.Fprintln(out, "Wrote", path)
			return nil
		case "edit":
			target := "global"
			if len(args) > 1 {
				target = args[1]
			}
			var path string
			var cfg Config
			if target == "repo" {
				st, err := mustStore()
				if err != nil {
					return err
				}
				path = filepath.Join(st.Root, configDir, "config.yml")
				cfg = loadConfig(st.Root)
			} else if target == "global" {
				path = globalConfigPath()
				if path == "" {
					return fmt.Errorf("cannot determine home directory")
				}
				if _, err := os.Stat(path); os.IsNotExist(err) {
					if _, err := initGlobalConfig(false); err != nil {
						return err
					}
				}
				cfg = loadConfig("")
			} else {
				return fmt.Errorf("usage: spec config edit [global|repo]")
			}
			fmt.Fprintf(out, "Opening %s with %s\n", path, cfg.EditorCommand())
			cmd := exec.Command(cfg.EditorCommand(), path)
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return cmd.Run()
		case "set":
			if len(args) != 3 && len(args) != 4 {
				return fmt.Errorf("usage: spec config set <agents.GROUP.model|agents.GROUP.effort> <value> [global|repo]")
			}
			target := "repo"
			if len(args) == 4 {
				target = args[3]
			}
			var path string
			if target == "repo" {
				st, err := mustStore()
				if err != nil {
					return err
				}
				path = filepath.Join(st.Root, configDir, "config.yml")
			} else if target == "global" {
				path = globalConfigPath()
				if path == "" {
					return fmt.Errorf("cannot determine home directory")
				}
			} else {
				return fmt.Errorf("usage: spec config set <path> <value> [global|repo]")
			}
			if err := setStructuredAgentConfigValue(path, args[1], args[2]); err != nil {
				return err
			}
			fmt.Fprintf(out, "Set %s in %s\n", args[1], path)
			return nil
		case "keys":
			width := len("key")
			for _, k := range configKeys {
				if len(k.Name) > width {
					width = len(k.Name)
				}
			}
			fmt.Fprintf(out, "%-*s %-11s %s\n", width, "key", "scope", "description")
			for _, k := range configKeys {
				fmt.Fprintf(out, "%-*s %-11s %s\n", width, k.Name, k.Scope, k.Description())
			}
			return nil
		case "suggest":
			return cmdConfigSuggest(out, errOut, args[1:])
		case "preset":
			return cmdConfigPreset(out, errOut, args[1:])
		default:
			return fmt.Errorf("usage: spec config [init|edit|set|keys|suggest|preset] [global|repo]")
		}
	}
	st, _ := mustStore()
	cfg := loadConfig(st.Root)
	fmt.Fprintf(out, "global config: %s\n", globalConfigPath())
	report, err := cfg.Report()
	fmt.Fprintln(out, report)
	return err
}

func cmdImport(out, errOut io.Writer, args []string) error {
	snapshot := false
	file := ""
	for _, a := range args {
		switch {
		case a == "--snapshot":
			snapshot = true
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			if file != "" {
				return fmt.Errorf("usage: spec import [--snapshot] <file>")
			}
			file = a
		}
	}
	if file == "" {
		return fmt.Errorf("usage: spec import [--snapshot] <file>")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	title := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	text := toUTF8(data)
	meta, body := parseFrontmatter(text)
	if t := metaGet(meta, "title", ""); t != "" {
		title = t
	} else {
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "# ") {
				title = strings.TrimSpace(line[2:])
				break
			}
		}
	}
	// Carry over the source file's frontmatter keys (status, depends_on,
	// custom metadata); tool-assigned keys win so id/type/source stay sane.
	extra := map[string][]string{}
	for k, vals := range meta {
		switch k {
		case "id", "type", "title", metaSource, metaSourceHash, metaSourceFrozen, metaImportedBodyHash:
		default:
			extra[k] = vals
		}
	}
	extra[metaSource] = []string{sourcePathForMeta(st.Root, file)}
	extra[metaSourceHash] = []string{hashBytes(data)}
	extra[metaImportedBodyHash] = []string{bodyDigest(substituteFacts(body, st.Root))}
	if snapshot {
		extra[metaSourceFrozen] = []string{"true"}
	}
	if _, ok := extra["status"]; !ok {
		extra["status"] = []string{"accepted"} // reference doc, not a draft
	}
	s, err := st.Create("imported", title, body, extra)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Imported", file, "->", s.Path)
	if snapshot {
		fmt.Fprintln(out, "  recorded as a frozen snapshot")
	}
	return nil
}

var langByExt = map[string]string{
	".go": "Go", ".py": "Python", ".js": "JavaScript", ".ts": "TypeScript",
	".rs": "Rust", ".java": "Java", ".c": "C", ".h": "C/C++", ".cpp": "C++",
	".rb": "Ruby", ".sh": "Shell", ".md": "Markdown", ".yml": "YAML", ".yaml": "YAML",
	".json": "JSON", ".toml": "TOML",
}

func cmdAnalyze(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	langs := map[string]int{}
	files := 0
	filepath.Walk(st.Root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if strings.HasPrefix(info.Name(), ".") && path != st.Root {
				return filepath.SkipDir
			}
			return nil
		}
		files++
		if lang, ok := langByExt[filepath.Ext(path)]; ok {
			langs[lang]++
		}
		return nil
	})
	specs := st.Specs()
	fmt.Fprintf(out, "Repository: %s\n", st.Root)
	fmt.Fprintf(out, "Files: %d\n", files)
	fmt.Fprintln(out, "Languages:")
	keys := make([]string, 0, len(langs))
	for k := range langs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return langs[keys[i]] > langs[keys[j]] })
	for _, k := range keys {
		fmt.Fprintf(out, "  %-12s %d\n", k, langs[k])
	}
	byType := map[string]int{}
	byStatus := map[string]int{}
	for _, s := range specs {
		byType[s.Type()]++
		byStatus[s.Status()]++
	}
	fmt.Fprintf(out, "Specs: %d\n", len(specs))
	for k, v := range byType {
		fmt.Fprintf(out, "  %-10s %d\n", k, v)
	}
	for k, v := range byStatus {
		fmt.Fprintf(out, "  status %-12s %d\n", k, v)
	}
	return nil
}

func cmdSearch(out, errOut io.Writer, query string) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	return clipkg.Search(st, out, errOut, query)
}

var reqPattern = regexp.MustCompile(`REQ-\d+`)

func cmdStatus(out, errOut io.Writer) error { return statusReport(out, errOut, false) }

func statusSkillTargetProblems(root string, targets []string, name string, src skillSource) int {
	problems := 0
	var srcFiles map[string][]byte
	if src.Kind != "" {
		srcFiles, _ = skillFilesForSource(src)
	}
	for _, t := range targets {
		dst := joinTarget(root, t, name)
		if src.Kind == "" {
			if _, err := os.Lstat(dst); err != nil {
				problems++
			}
			continue
		}
		switch skillInstallStatus(root, dst, src, srcFiles) {
		case "current", "copied":
		default:
			problems++
		}
	}
	return problems
}

// gitStatusLines builds the Git block for spec status: a headline
// (branch · remote URL), a state line (clean · up to date with
// origin/master), then — when dirty — the changed file list and, when
// `sem` is on PATH, its semantic diff (the same tool `inv status` runs).
// nil when root isn't a git worktree.

// writerIsTerminal reports whether out is a character device — gates
// ANSI color so piped output stays clean.
func writerIsTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// colorGitState colorizes the state line of the Git block — clean is
// green, uncommitted amber, unpushed/behind red.
func colorGitState(l string) string {
	switch {
	case strings.HasPrefix(l, "clean"):
		return "\x1b[32m" + l + "\x1b[0m"
	case strings.Contains(l, "uncommitted"):
		return "\x1b[33m" + l + "\x1b[0m"
	case strings.Contains(l, "unpushed") || strings.Contains(l, "behind") || strings.Contains(l, "not on any remote"):
		return "\x1b[31m" + l + "\x1b[0m"
	}
	return l
}

func gitStatusLines(root string) []string {
	if _, err := gitOut(root, "rev-parse", "--git-dir"); err != nil {
		return nil
	}
	head := strings.TrimSpace(mustGit(root, "branch", "--show-current"))
	if head == "" {
		head = "detached HEAD " + strings.TrimSpace(mustGit(root, "rev-parse", "--short", "HEAD"))
	}
	if url := strings.TrimSpace(mustGit(root, "remote", "get-url", "origin")); url != "" {
		head += " — " + url
	}
	var files []string
	for _, l := range strings.Split(mustGit(root, "status", "--porcelain"), "\n") {
		if l != "" {
			files = append(files, l)
		}
	}
	var parts []string
	if len(files) == 0 {
		parts = append(parts, "clean")
	} else {
		noun := "files"
		if len(files) == 1 {
			noun = "file"
		}
		diff := fmt.Sprintf("%d uncommitted %s", len(files), noun)
		// +adds -dels across staged+unstaged changes vs HEAD
		var adds, dels int
		for _, l := range strings.Split(mustGit(root, "diff", "HEAD", "--numstat"), "\n") {
			var a, d int
			if _, err := fmt.Sscanf(l, "%d %d", &a, &d); err == nil {
				adds += a
				dels += d
			}
		}
		if adds+dels > 0 {
			diff += fmt.Sprintf(" (+%d -%d)", adds, dels)
		}
		parts = append(parts, diff)
	}
	if upstream := strings.TrimSpace(mustGit(root, "rev-parse", "--abbrev-ref", "@{upstream}")); upstream != "" {
		// left-right count: <upstream-only>\t<HEAD-only>
		f := strings.Fields(mustGit(root, "rev-list", "--left-right", "--count", upstream+"...HEAD"))
		var behind, ahead int
		if len(f) == 2 {
			fmt.Sscanf(f[0], "%d", &behind)
			fmt.Sscanf(f[1], "%d", &ahead)
		}
		switch {
		case ahead == 0 && behind == 0:
			parts = append(parts, "up to date with "+upstream)
		case ahead > 0 && behind > 0:
			parts = append(parts, fmt.Sprintf("%d unpushed, %d behind %s", ahead, behind, upstream))
		case ahead > 0:
			parts = append(parts, fmt.Sprintf("%d unpushed commit(s)", ahead))
		default:
			parts = append(parts, fmt.Sprintf("%d behind %s", behind, upstream))
		}
	} else if n := strings.TrimSpace(mustGit(root, "rev-list", "--count", "HEAD", "--not", "--remotes")); n != "" && n != "0" {
		parts = append(parts, n+" commit(s) not on any remote")
	} else {
		parts = append(parts, "no upstream — nothing to push")
	}
	lines := []string{head, strings.Join(parts, " · ")}
	const fileCap = 12
	for i, f := range files {
		if i == fileCap {
			lines = append(lines, fmt.Sprintf("… +%d more", len(files)-fileCap))
			break
		}
		lines = append(lines, f)
	}
	// sem: the semantic diff `inv status` shows — same PATH detection
	if len(files) > 0 {
		if sem, err := exec.LookPath("sem"); err == nil {
			cmd := exec.Command(sem)
			cmd.Dir = root
			if b, err := cmd.Output(); err == nil {
				out := ansiRe.ReplaceAllString(string(b), "")
				lines = append(lines, strings.Split(strings.TrimRight(out, "\n"), "\n")...)
			}
		}
	}
	return lines
}

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

// cmdPs lists specs still in flight — the queue, not the dashboard
// (FEAT-035). Sorted by configured status order, then id. It also shows
// the most recent apply-journal run per in-flight spec (FEAT-104) so a
// failed or interrupted apply is visible without rerunning anything.
func cmdPs(out, errOut io.Writer) error {
	return cmdPsArgs(out, errOut, nil)
}

func cmdPsArgs(out, errOut io.Writer, args []string) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	return clipkg.Ps(st, loadConfig(st.Root), out, errOut, args)
}

// lastJournalByTarget returns the newest journal entry per target id.
func lastJournalByTarget(root string) map[string]applyJournalEntry {
	return clipkg.LastJournalByTarget(root)
}

// inFlightSpecs returns non-idea, non-archived specs whose status is
// neither done nor settled, sorted by configured status order then id.
// Accepted features and tasks are in flight until implemented. Other types
// are settled once accepted for queue purposes.
func inFlightSpecs(st Store, cfg Config) []Spec { return clipkg.InFlightSpecs(st, cfg) }

func statusReport(out, errOut io.Writer, asJSON bool) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if asJSON {
		return writeJSON(out, buildStatusJSON(st, cfg))
	}
	specs := st.Specs()

	// ideas are counted separately: they have their own statuses
	byType := map[string]int{}
	byStatus := map[string]int{}
	ideaStatus := map[string]int{}
	ideas, archived := 0, 0
	for _, s := range specs {
		if s.Archived {
			archived++
			continue
		}
		if s.IsIdea() {
			ideas++
			ideaStatus[s.Status()]++
			continue
		}
		byType[s.Type()]++
		byStatus[s.Status()]++
	}

	fmt.Fprintf(out, "Repository: %s\n\n", st.Root)
	if _, source := roleFor(st, cfg); source != "" {
		fmt.Fprintf(out, "Role: %s\n", source)
	} else if personaMissing(cfg.Persona) {
		fmt.Fprintf(out, "Role: persona %q (MISSING — %s; create it with `spec persona new %s` or clear it)\n",
			cfg.Persona, personaPath(cfg.Persona), cfg.Persona)
	}
	if lines := gitStatusLines(st.Root); len(lines) > 0 {
		fmt.Fprintf(out, "Git: %s\n", lines[0])
		for i, l := range lines[1:] {
			if i == 0 && writerIsTerminal(out) {
				l = colorGitState(l)
			}
			fmt.Fprintf(out, "     %s\n", l)
		}
	}
	{
		local, managed, stale := 0, 0, 0
		targets := skillTargets(cfg)
		repoSet := stringSet(configFileSkills(repoConfigPath(st.Root)))
		globalSet := stringSet(configFileSkills(globalConfigPath()))
		var globalTargets []string
		for _, name := range skillNames(st, cfg) {
			src := resolveSkill(st, cfg, name)
			switch src.Kind {
			case "repo":
				local++
			case "library", "built-in":
				managed++
			}
			if isDir(repoSkillDir(st.Root, name)) || repoSet[name] {
				stale += statusSkillTargetProblems(st.Root, targets, name, src)
			}
			if skillUsesGlobalTargets(st, repoSet, globalSet, name) {
				if globalTargets == nil {
					globalTargets = skillGlobalTargets()
				}
				stale += statusSkillTargetProblems(st.Root, globalTargets, name, resolveGlobalSkill(name))
			}
		}
		fmt.Fprintf(out, "Skills: %d managed, %d local, %d available", managed, local, len(availableSkills(st, cfg)))
		if stale > 0 {
			fmt.Fprintf(out, ", %d stale/missing — spec sync", stale)
		}
		fmt.Fprintln(out)
	}
	if hs := specHooksSummary(st.Root); hs != "" {
		fmt.Fprintf(out, "Spec hooks: %s\n", hs)
	}
	if rs := loadReminders(st.Root); len(rs) > 0 {
		due := dueReminders(st.Root)
		if len(due) > 0 {
			var ids []string
			for _, r := range due {
				ids = append(ids, r.ID)
			}
			fmt.Fprintf(out, "Reminders: %d due (%s)\n", len(due), strings.Join(ids, ", "))
		} else {
			fmt.Fprintf(out, "Reminders: %d tracked, none due\n", len(rs))
		}
	} else {
		fmt.Fprintln(out, "Reminders: none (.spec/reminders.yml)")
	}
	if ideas > 0 {
		var parts []string
		for _, status := range cfg.IdeaStatuses {
			if ideaStatus[status] > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", ideaStatus[status], status))
			}
		}
		fmt.Fprintf(out, "Inbox: %d idea(s) (%s) — spec inbox\n\n", ideas, strings.Join(parts, ", "))
	}
	fmt.Fprintf(out, "Specs: %d\n", len(specs)-ideas-archived)
	for _, t := range []string{"project", "feature", "task", "adr", "imported"} {
		if byType[t] > 0 {
			fmt.Fprintf(out, "  %-10s %d\n", t, byType[t])
		}
	}
	// active statuses first; done_statuses grouped under "finished"
	fmt.Fprintln(out, "By status:")
	printStatuses := func(done bool, indent string) {
		for _, status := range cfg.Statuses {
			if byStatus[status] > 0 && cfg.IsDone(status) == done {
				fmt.Fprintf(out, "%s%-12s %d\n", indent, status, byStatus[status])
			}
		}
	}
	printStatuses(false, "  ")
	for status, n := range byStatus {
		if !cfg.ValidStatus(status) {
			fmt.Fprintf(out, "  %-12s %d (not in config)\n", status, n)
		}
	}
	for _, status := range cfg.Statuses {
		if byStatus[status] > 0 && cfg.IsDone(status) {
			fmt.Fprintln(out, "  finished:")
			printStatuses(true, "    ")
			break
		}
	}
	if archived > 0 {
		fmt.Fprintf(out, "Archived: %d (specs/%s/)\n", archived, archiveDirName)
	}

	// Requirement coverage
	defined := map[string]bool{}
	var order []string
	for _, s := range specs {
		if s.Type() != "project" {
			continue
		}
		for _, m := range reqPattern.FindAllString(s.Body, -1) {
			if !defined[m] {
				defined[m] = true
				order = append(order, m)
			}
		}
	}
	if len(order) > 0 {
		covered := 0
		for _, req := range order {
			for _, s := range specs {
				if s.Type() != "feature" {
					continue
				}
				if strings.Contains(strings.Join(reqPattern.FindAllString(s.Body, -1), " "), req) {
					covered++
					break
				}
			}
		}
		fmt.Fprintf(out, "\nRequirements: %d/%d traced to features\n", covered, len(order))
	}

	deps := 0
	for _, s := range specs {
		deps += len(s.Field("depends_on"))
	}
	if deps > 0 {
		fmt.Fprintf(out, "Dependencies: %d declared\n", deps)
	}
	if c := findCycle(specs); c != nil {
		fmt.Fprintf(out, "Warning: dependency cycle: %s\n", strings.Join(c, " -> "))
	}

	ag, aerr := resolveAgent(cfg)
	switch {
	case aerr != nil:
		fmt.Fprintf(out, "Agent: error: %s\n", aerr)
	case ag != nil:
		fmt.Fprintf(out, "Agent: %s\n", ag.Name)
	default:
		fmt.Fprintln(out, "Agent: none configured")
	}
	return nil
}

// cmdPrecheck runs the pre_commit: list standalone (FEAT-041) — the entry
// point the pre-commit hook calls, and a way to test checks without
// committing.
func cmdPrecheck(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if len(cfg.PreCommit) == 0 {
		fmt.Fprintln(out, "No pre-commit checks configured (set `pre_commit: [cmd, ...]` in config).")
		return nil
	}
	return runChecks(st.Root, cfg, cfg.PreCommit, out, errOut)
}

// cmdBuild runs the build: command list — the canonical "how do I
// build this repo" entrypoint, standalone like spec verify/precheck.
func cmdBuild(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if len(cfg.Build) == 0 {
		fmt.Fprintln(out, "No build commands configured (set `build: [cmd, ...]` in config).")
		return nil
	}
	return runChecks(st.Root, cfg, cfg.Build, out, errOut)
}

// cmdClean runs only the explicitly configured cleanup list.
func cmdClean(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if len(cfg.Clean) == 0 {
		fmt.Fprintln(out, "No cleanup commands configured (set `clean: [cmd, ...]` in config).")
		return nil
	}
	return runCommandList(st.Root, cfg, cfg.Clean, "cleanup command", "Cleanup complete.", out, errOut)
}

// cmdDeploy runs the deploy: pipeline — unlike the check lists, deploy
// steps are dependent, so it stops on the first failure.
func cmdDeploy(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if len(cfg.Deploy) == 0 {
		fmt.Fprintln(out, "No deploy commands configured (set `deploy: [cmd, ...]` in config).")
		return nil
	}
	return runPipeline(st.Root, cfg, cfg.Deploy, out, errOut)
}

// cmdAudit runs the audit: command list — non-gating health checks
// (FEAT-117). Nothing else calls it: verify stays the gate, audit only
// reports findings.
func cmdAudit(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if len(cfg.Audit) == 0 {
		fmt.Fprintln(out, "No audit commands configured (set `audit: [cmd, ...]` in config).")
		return nil
	}
	return runAudit(st.Root, cfg, cfg.Audit, out, errOut)
}

// runAudit runs every command like runCommandList, but a command that ran
// and exited non-zero reports a finding (WARN — the npm audit convention),
// which is distinct from a command that could not run at all (FAIL).
// Findings and failures both return non-zero.
func runAudit(root string, cfg Config, cmds []string, out, errOut io.Writer) error {
	argvs := make([][]string, len(cmds))
	for i, entry := range cmds {
		argv, err := splitArgs(entry)
		if err != nil {
			return fmt.Errorf("audit %q: %w", entry, err)
		}
		argvs[i] = argv
	}
	findings, broken := 0, 0
	for i, entry := range cmds {
		argv := argvs[i]
		if len(argv) == 0 {
			continue
		}
		fmt.Fprintf(out, "── %s\n", entry)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		var exitErr *exec.ExitError
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			fmt.Fprintf(out, "FAIL  %s (timed out after %ds)\n", entry, cfg.AgentTimeout)
			broken++
		case errors.As(runErr, &exitErr):
			fmt.Fprintf(out, "WARN  %s (exit %d)\n", entry, exitErr.ExitCode())
			findings++
		case runErr != nil:
			fmt.Fprintf(out, "FAIL  %s (%v)\n", entry, runErr)
			broken++
		default:
			fmt.Fprintf(out, "PASS  %s\n", entry)
		}
	}
	switch {
	case broken > 0:
		return fmt.Errorf("audit: %d finding(s), %d check(s) could not run", findings, broken)
	case findings > 0:
		return fmt.Errorf("audit: %d finding(s)", findings)
	}
	fmt.Fprintln(out, "Audit clean.")
	return nil
}

// runPipeline runs commands in order, stopping at the first failure —
// the semantics for dependent steps (deploy:). Otherwise identical to
// runChecks: plain argv, agent_timeout per command.
func runPipeline(root string, cfg Config, cmds []string, out, errOut io.Writer) error {
	for _, step := range cmds {
		argv, err := splitArgs(step)
		if err != nil {
			return fmt.Errorf("deploy %q: %w", step, err)
		}
		if len(argv) == 0 {
			continue
		}
		fmt.Fprintf(out, "── %s\n", step)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			return fmt.Errorf("deploy %q timed out after %ds", step, cfg.AgentTimeout)
		case runErr != nil:
			return fmt.Errorf("deploy %q failed: %w", step, runErr)
		}
		fmt.Fprintf(out, "OK    %s\n", step)
	}
	fmt.Fprintln(out, "Deploy complete.")
	return nil
}

func runChecks(root string, cfg Config, checks []string, out, errOut io.Writer) error {
	return runCommandList(root, cfg, checks, "check", "All checks passed.", out, errOut)
}

// runCommandList runs every command in root; all run even if one fails.
// Commands are split with splitArgs and all are parsed before any runs,
// so a quoting error runs nothing.
func runCommandList(root string, cfg Config, cmds []string, label, success string, out, errOut io.Writer) error {
	argvs := make([][]string, len(cmds))
	for i, entry := range cmds {
		argv, err := splitArgs(entry)
		if err != nil {
			return fmt.Errorf("%s %q: %w", label, entry, err)
		}
		argvs[i] = argv
	}
	failed := 0
	for i, entry := range cmds {
		argv := argvs[i]
		if len(argv) == 0 {
			continue
		}
		fmt.Fprintf(out, "── %s\n", entry)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			fmt.Fprintf(out, "FAIL  %s (timed out after %ds)\n", entry, cfg.AgentTimeout)
			failed++
		case runErr != nil:
			fmt.Fprintf(out, "FAIL  %s (%v)\n", entry, runErr)
			failed++
		default:
			fmt.Fprintf(out, "PASS  %s\n", entry)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d %s(s) failed", failed, label)
	}
	fmt.Fprintln(out, success)
	return nil
}

func cmdValidate(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	specs := st.Specs()
	errs := 0
	fail := func(format string, args ...any) {
		fmt.Fprintf(out, "FAIL  "+format+"\n", args...)
		errs++
	}
	ids := map[string]bool{}
	for _, s := range specs {
		rel, _ := filepath.Rel(st.Root, s.Path)
		rel = filepath.ToSlash(rel)
		if s.ID() == "" {
			fail("%s: missing id", rel)
		} else if ids[s.ID()] {
			fail("%s: duplicate id %s", rel, s.ID())
		}
		ids[s.ID()] = true
		if s.Type() == "" {
			fail("%s: missing type", rel)
		}
		// type must agree with the id prefix and the directory it lives in
		if prefix, ok := prefixes[s.Type()]; ok {
			if !strings.HasPrefix(s.ID(), prefix+"-") {
				fail("%s (%s): type %s doesn't match id prefix (want %s-xxx)", rel, s.ID(), s.Type(), prefix)
			}
			if top := st.TypeDirOf(s); top != typeDir(s.Type()) {
				fail("%s (%s): type %s doesn't match directory %s (want specs/%s or specs/%s/%s)",
					rel, s.ID(), s.Type(), top, typeDir(s.Type()), archiveDirName, typeDir(s.Type()))
			}
		}
		if !cfg.ValidStatusFor(s.Type(), s.Status()) {
			fail("%s (%s): unknown status %q (valid for %s: %s)", rel, s.ID(), s.Status(), s.Type(), strings.Join(cfg.StatusesFor(s.Type()), ", "))
		}
		if s.Type() == "task" {
			kinds := s.Field("kind")
			if len(kinds) > 1 {
				fail("%s (%s): task kind must have a single value", rel, s.ID())
			}
			for _, kind := range kinds {
				if !validTaskKinds[kind] {
					fail("%s (%s): unknown task kind %q (want bug|refactor|migration|investigation|chore)", rel, s.ID(), kind)
				}
			}
		}
		for _, sec := range requiredSectionsFor(st.Root, s.Type()) {
			found := false
			for _, have := range s.Sections() {
				if strings.EqualFold(have, sec) {
					found = true
				}
			}
			if !found {
				fail("%s (%s): missing section %q", rel, s.ID(), sec)
			}
		}
	}
	for _, s := range specs {
		for _, dep := range s.Field("depends_on") {
			if _, ok := parseCrossRepoRef(dep); ok {
				// Cross-repo refs are resolved against local sibling repos;
				// a missing sibling is a warning (spec check), not a hard
				// validation failure — the checkout may be absent here.
				continue
			}
			if st.Get(dep) == nil {
				fail("%s: depends_on references unknown spec %s", s.ID(), dep)
			}
		}
	}
	if c := findCycle(specs); c != nil {
		fail("dependency cycle: %s", strings.Join(c, " -> "))
	}
	// Requirement traceability: every REQ defined in project specs should be
	// referenced by at least one feature, and feature references must exist.
	defined := map[string]bool{}
	for _, s := range specs {
		if s.Type() == "project" {
			for _, m := range reqPattern.FindAllString(s.Body, -1) {
				defined[m] = true
			}
		}
	}
	for _, s := range specs {
		if s.Type() != "feature" {
			continue
		}
		for _, m := range reqPattern.FindAllString(s.Body, -1) {
			if !defined[m] {
				fail("%s: references undefined requirement %s", s.ID(), m)
			}
		}
	}
	if errs == 0 {
		fmt.Fprintf(out, "OK  %d specs valid\n", len(specs))
		return nil
	}
	return fmt.Errorf("%d validation error(s)", errs)
}

func cmdExport(out, errOut io.Writer, file string) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	return clipkg.Export(st, out, errOut, file)
}

type roadmapDependency struct {
	id        string
	title     string
	typ       string
	status    string
	path      string
	missing   bool
	satisfied bool
	external  bool   // cross-repo reference
	repo      string // resolved upstream repo root (external only)
	repoName  string // display name (alias or basename)
	detail    string // human explanation when unresolved
}

type roadmapEntry struct {
	spec     Spec
	blockers []roadmapDependency
}

// roadmapDependencyState resolves one dependency using the type-aware
// satisfaction rules in FEAT-063.
func roadmapDependencyState(cfg Config, byID map[string]Spec, id string) roadmapDependency {
	if ref, ok := parseCrossRepoRef(id); ok {
		return crossRepoRoadmapDependency(cfg, ref)
	}
	d := roadmapDependency{id: id, status: "missing", missing: true}
	s, ok := byID[id]
	if !ok {
		return d
	}
	d = roadmapDependency{
		id:     id,
		title:  s.Title(),
		typ:    s.Type(),
		status: s.Status(),
		path:   s.Path,
	}
	switch s.Type() {
	case "project", "feature":
		d.satisfied = s.Status() == "implemented" && !s.Archived
	case "task":
		// Completed tasks are execution history, so later archiving does not
		// undo the fact that the prerequisite work was completed.
		d.satisfied = s.Status() == "implemented"
	case "adr":
		d.satisfied = s.Status() == "accepted" && !s.Archived
	case "imported":
		d.satisfied = !s.Archived && !cfg.IsDone(s.Status())
	}
	if cfg.IsDone(s.Status()) || s.IsIdea() || s.IsDeferred() {
		d.satisfied = false
	}
	return d
}

// crossRepoRoadmapDependency adapts a resolved cross-repo reference into
// the roadmap's dependency shape. Unresolved refs report missing=true and
// a human detail so the blocked section can explain them.
func crossRepoRoadmapDependency(cfg Config, ref crossRepoRef) roadmapDependency {
	st := loadCrossRepoStatus(cfg, ref)
	d := roadmapDependency{
		id:       ref.key(),
		title:    st.title,
		typ:      st.typ,
		status:   st.status,
		external: true,
		repo:     st.root,
		repoName: ref.alias,
		detail:   st.detail,
	}
	if !st.found {
		d.missing = true
		d.satisfied = false
		return d
	}
	d.satisfied = st.satisfied
	return d
}

// activeRoadmapSpec reports whether s is forward-looking typed work for the
// operational roadmap. ADRs settle by acceptance rather than implementation.
func activeRoadmapSpec(cfg Config, s Spec) bool {
	if s.Archived || s.IsIdea() || s.IsDeferred() || cfg.IsDone(s.Status()) {
		return false
	}
	switch s.Type() {
	case "project", "feature", "task":
		return s.Status() != "implemented"
	case "adr":
		return s.Status() != "accepted"
	}
	return false
}

func sortRoadmapEntries(cfg Config, entries []roadmapEntry) {
	order := map[string]int{}
	for i, status := range cfg.Statuses {
		order[status] = i
	}
	sort.Slice(entries, func(i, j int) bool {
		oi, okI := order[entries[i].spec.Status()]
		if !okI {
			oi = -1
		}
		oj, okJ := order[entries[j].spec.Status()]
		if !okJ {
			oj = -1
		}
		if oi != oj {
			return oi > oj // nearest completion first: reverse lifecycle order
		}
		return entries[i].spec.ID() < entries[j].spec.ID()
	})
}

func sortRoadmapIdeas(ideas []Spec) {
	sort.SliceStable(ideas, func(i, j int) bool {
		ci, cj := metaGet(ideas[i].Meta, "created", ""), metaGet(ideas[j].Meta, "created", "")
		if ci != cj {
			return ci > cj
		}
		return ideas[i].ID() > ideas[j].ID()
	})
}

func roadmapSpecLink(root, path string) string {
	rel, _ := filepath.Rel(root, path)
	return filepath.ToSlash(rel)
}

func writeRoadmapEntry(b *strings.Builder, root string, s Spec) {
	fmt.Fprintf(b, "- **%s** — [%s](%s) (%s, %s)\n",
		s.ID(), s.Title(), roadmapSpecLink(root, s.Path), s.Type(), s.Status())
}

type operationalRoadmap struct {
	ready    []roadmapEntry
	blocked  []roadmapEntry
	ideas    []Spec
	deferred []Spec
}

// collectOperationalRoadmap is the shared readiness calculation behind
// spec roadmap and advisory recommendation logic.
func collectOperationalRoadmap(st Store, cfg Config) operationalRoadmap {
	var out operationalRoadmap
	specs := st.Specs()
	byID := make(map[string]Spec, len(specs))
	for _, s := range specs {
		byID[s.ID()] = s
	}
	for _, s := range specs {
		switch {
		case s.Archived:
			continue
		case s.IsDeferred():
			out.deferred = append(out.deferred, s)
		case s.IsIdea():
			if s.Status() == ideaRefined {
				out.ideas = append(out.ideas, s)
			}
		case activeRoadmapSpec(cfg, s):
			entry := roadmapEntry{spec: s}
			for _, depID := range s.Field("depends_on") {
				dep := roadmapDependencyState(cfg, byID, depID)
				if !dep.satisfied {
					entry.blockers = append(entry.blockers, dep)
				}
			}
			if len(entry.blockers) == 0 {
				out.ready = append(out.ready, entry)
			} else {
				out.blocked = append(out.blocked, entry)
			}
		}
	}
	sortRoadmapEntries(cfg, out.ready)
	sortRoadmapEntries(cfg, out.blocked)
	sortRoadmapIdeas(out.ideas)
	return out
}

func writeOperationalRoadmap(st Store, cfg Config) string {
	rm := collectOperationalRoadmap(st, cfg)
	ready, blocked, ideas := rm.ready, rm.blocked, rm.ideas

	var b strings.Builder
	b.WriteString("# Roadmap\n\nGenerated by `spec roadmap`.\n")
	wrote := false
	if len(ready) > 0 {
		b.WriteString("\n## Ready to advance\n\n")
		for _, entry := range ready {
			writeRoadmapEntry(&b, st.Root, entry.spec)
		}
		wrote = true
	}
	if len(blocked) > 0 {
		b.WriteString("\n## Blocked\n\n")
		for _, entry := range blocked {
			writeRoadmapEntry(&b, st.Root, entry.spec)
			for _, dep := range entry.blockers {
				if dep.external {
					switch {
					case dep.missing && dep.detail != "":
						fmt.Fprintf(&b, "  - blocked by **%s** (external, unresolved: %s)\n", dep.id, dep.detail)
					case dep.missing:
						fmt.Fprintf(&b, "  - blocked by **%s** (external, missing)\n", dep.id)
					default:
						fmt.Fprintf(&b, "  - blocked by **%s** — %s (%s, external, %s)\n",
							dep.id, dep.title, dep.typ, dep.status)
					}
				} else if dep.missing {
					fmt.Fprintf(&b, "  - blocked by **%s** (missing)\n", dep.id)
				} else {
					fmt.Fprintf(&b, "  - blocked by **%s** — [%s](%s) (%s, %s)\n",
						dep.id, dep.title, roadmapSpecLink(st.Root, dep.path), dep.typ, dep.status)
				}
			}
		}
		wrote = true
	}
	if len(ideas) > 0 {
		b.WriteString("\n## Ready to promote\n\n")
		for _, idea := range ideas {
			suggested := metaGet(idea.Meta, "suggested_type", "")
			if suggested != "" {
				suggested = "; suggested " + suggested
			}
			fmt.Fprintf(&b, "- **%s** — [%s](%s) (idea, refined%s)\n",
				idea.ID(), idea.Title(), roadmapSpecLink(st.Root, idea.Path), suggested)
		}
		wrote = true
	}
	if len(rm.deferred) > 0 {
		b.WriteString("\n## Deferred\n\n")
		for _, s := range rm.deferred {
			writeRoadmapEntry(&b, st.Root, s)
			if reason := metaGet(s.Meta, "deferred_reason", ""); reason != "" {
				fmt.Fprintf(&b, "  - %s\n", strings.Join(strings.Fields(reason), " "))
			}
		}
		wrote = true
	}
	if !wrote {
		b.WriteString("\nNo active work.\n")
	}
	return b.String()
}

// writeInventoryRoadmap renders the pre-FEAT-063 status-grouped inventory.
func writeInventoryRoadmap(st Store, cfg Config) string {
	groups := map[string][]Spec{}
	for _, s := range st.Specs() {
		if s.IsIdea() || s.Archived || s.IsCompletedTask() {
			continue
		}
		groups[s.Status()] = append(groups[s.Status()], s)
	}
	// configured statuses first, then any others found in the wild
	order := append([]string{}, cfg.Statuses...)
	for s := range groups {
		if !cfg.ValidStatus(s) {
			order = append(order, s)
		}
	}
	var b strings.Builder
	b.WriteString("# Roadmap\n\nGenerated by `spec roadmap`.\n")
	for _, status := range order {
		items := groups[status]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s%s\n\n", strings.ToUpper(status[:1]), status[1:])
		for _, s := range items {
			fmt.Fprintf(&b, "- **%s** — [%s](%s) (%s)\n", s.ID(), s.Title(), roadmapSpecLink(st.Root, s.Path), s.Type())
		}
	}
	return b.String()
}

func writeRoadmapOutput(out io.Writer, file, text string) error {
	if file == "" || file == "-" {
		fmt.Fprint(out, text)
		return nil
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "Wrote", file)
	return nil
}

func cmdRoadmapMode(out, errOut io.Writer, file string, inventory bool) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if inventory {
		return writeRoadmapOutput(out, file, writeInventoryRoadmap(st, cfg))
	}
	return writeRoadmapOutput(out, file, writeOperationalRoadmap(st, cfg))
}

// cmdRoadmapJSON emits the roadmap in machine-readable form (ADR-006).
// A filename argument is not meaningful in JSON mode and is rejected so a
// caller can't silently drop the file they asked for.
func cmdRoadmapJSON(out io.Writer, file string, inventory bool) error {
	if file != "" && file != "-" {
		return fmt.Errorf("--json writes to stdout; drop the file argument or pipe/redirect instead")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if inventory {
		return writeJSON(out, buildInventoryRoadmapJSON(st, cfg))
	}
	return writeJSON(out, buildOperationalRoadmapJSON(st, cfg))
}

func cmdRoadmap(out, errOut io.Writer, file string) error {
	return cmdRoadmapMode(out, errOut, file, false)
}

// findCycle returns one dependency cycle (as an id path) or nil if the
// depends_on graph is acyclic.
func findCycle(specs []Spec) []string {
	deps := map[string][]string{}
	for _, s := range specs {
		deps[s.ID()] = s.Field("depends_on")
	}
	const (
		white, gray, black = 0, 1, 2
	)
	color := map[string]int{}
	var stack []string
	var cycle []string
	var visit func(id string) bool
	visit = func(id string) bool {
		color[id] = gray
		stack = append(stack, id)
		for _, dep := range deps[id] {
			if _, known := deps[dep]; !known {
				continue
			}
			switch color[dep] {
			case gray: // back edge — found a cycle
				for i, v := range stack {
					if v == dep {
						cycle = append([]string{}, stack[i:]...)
						cycle = append(cycle, dep)
						return true
					}
				}
			case white:
				if visit(dep) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
		return false
	}
	for _, s := range specs {
		if color[s.ID()] == white && visit(s.ID()) {
			return cycle
		}
	}
	return nil
}

func cmdTrace(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	return clipkg.Trace(st, out, errOut)
}

// applyableStatus reports whether a spec is eligible for `spec apply`
// without --force: accepted/proposed projects, features, or tasks.
func applyableStatus(s Spec) bool {
	t := s.Type()
	return (t == "feature" || t == "project" || t == "task") &&
		(s.Status() == "accepted" || s.Status() == "proposed")
}

type applyOpts struct {
	Print    bool // output prompts instead of running the agent
	Force    bool // allow explicit ids with non-applyable status
	Yes      bool // skip the confirmation for implicit (no-id) runs
	NoVerify bool // skip verify commands after an agent run
	NoReview bool // skip the post-apply drift review of other affected specs
	Worktree bool // run one explicit target in a temporary git worktree

	flow          bool // flow owns verification and the final status transition
	allowDeferred bool // flow --force; not an apply gate override
}

// stdinIsTerminal reports whether stdin is interactive; a var so tests can
// override it.
var stdinIsTerminal = func() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func cmdApply(in io.Reader, out, errOut io.Writer, ids []string, opts applyOpts) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	var targets []Spec
	if len(ids) == 0 {
		// implicit scope: only approved (accepted) specs, never proposed
		for _, s := range st.Specs() {
			if !s.Archived && applyableStatus(s) && s.Status() == "accepted" {
				if !opts.Force {
					if findings := unresolvedPlaceholders(s.Body); len(findings) > 0 {
						fmt.Fprintf(out, "skipping %s: %d unresolved template placeholder(s) (see spec check)\n", s.ID(), len(findings))
						continue
					}
				}
				targets = append(targets, s)
			}
		}
		if len(targets) == 0 {
			fmt.Fprintln(out, "No accepted projects, features, or tasks to apply (name proposed specs explicitly: spec apply <id>).")
			return nil
		}
	} else {
		for _, id := range ids {
			s := st.Get(id)
			if s == nil {
				return fmt.Errorf("no spec with id %s", id)
			}
			if s.Archived {
				return fmt.Errorf("%s is archived — run spec unarchive %s first", s.ID(), s.ID())
			}
			if s.IsIdea() {
				return fmt.Errorf("%s is an idea — promote it to a spec first (spec promote %s <project|feature|task|adr>)", s.ID(), s.ID())
			}
			if !applyableStatus(*s) && !opts.Force {
				return fmt.Errorf("%s is %s (type %s) — apply targets accepted/proposed projects, features, or tasks (use --force to override)", s.ID(), s.Status(), s.Type())
			}
			if findings := unresolvedPlaceholders(s.Body); len(findings) > 0 && !opts.Force {
				return fmt.Errorf("%s has unresolved template placeholder(s) — fix them or use --force:%s", s.ID(), formatPlaceholderFindings(findings))
			}
			targets = append(targets, *s)
		}
	}
	if opts.Worktree {
		if opts.Print {
			return fmt.Errorf("--worktree cannot be combined with --print")
		}
		if len(ids) != 1 || len(targets) != 1 {
			return fmt.Errorf("--worktree requires exactly one explicit project, feature, or task id")
		}
	}

	var ag *agent
	cfg := loadConfig(st.Root)
	if !opts.Print {
		var aerr error
		ag, aerr = resolveAgentFor(cfg, implementationAgent)
		if aerr != nil {
			return aerr
		}
		if ag == nil {
			return fmt.Errorf("apply needs an LLM agent (set implementation_agent/implementation_agent_cmd or agent/agent_cmd, or use --print to output the prompts)")
		}
		// implicit scope starts agent runs nobody named — confirm first
		if len(ids) == 0 && !opts.Yes {
			if !stdinIsTerminal() {
				return fmt.Errorf("spec apply with no ids would run %s on %d spec(s); pass ids or --yes when not interactive", ag.Name, len(targets))
			}
			fmt.Fprintln(out, "Specs to apply:")
			for _, s := range targets {
				fmt.Fprintf(out, "  %s  %s\n", s.ID(), s.Title())
			}
			fmt.Fprintf(out, "Apply %d spec(s) via %s? [y/N] ", len(targets), ag.Name)
			answer, _ := bufio.NewReader(in).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
				return fmt.Errorf("aborted; no agent was run")
			}
		}
	}

	// Pre-apply hooks prepare the specs before prompt construction. Worktree
	// apply runs them inside the temporary worktree instead (see
	// applyInWorktree) so their edits are part of the imported diff.
	if !opts.Worktree && !opts.Print {
		if err := runPreApplyHooks(st, cfg, specIDList(targets), out, errOut); err != nil {
			return err
		}
		var err error
		targets, err = refreshApplyTargets(st, targets)
		if err != nil {
			return err
		}
		if opts.flow {
			for _, s := range targets {
				if _, err := flowTarget(st, loadConfig(st.Root), s.ID(), opts.allowDeferred); err != nil {
					return err
				}
				if !applyableStatus(s) {
					return fmt.Errorf("pre-apply hooks left %s at %s (type %s), not an apply target", s.ID(), s.Status(), s.Type())
				}
			}
		}
	}

	verifyNote := applyVerifyNote(st, cfg)
	if opts.Print {
		for _, s := range targets {
			printApplyPrompt(out, st, s, verifyNote, opts)
		}
		fmt.Fprintln(out, "# Paste the prompt(s) above into your agent CLI, or drop --print to run the configured agent directly.")
		return nil
	}

	type result struct {
		id, outcome string
		ok          bool
		changed     []string
	}
	var results []result
	var affected []string
	journalModel := ""
	if s, err := cfg.AgentSettings(implementationAgent); err == nil {
		journalModel = s.Model
	}
	for _, s := range targets {
		fmt.Fprintf(out, "Applying %s via %s…\n", s.ID(), ag.Name)
		var outcome string
		var changed []string
		var ok bool
		if opts.Worktree {
			outcome, ok, changed = applyInWorktree(st, cfg, ag, s, opts, out, errOut)
		} else {
			prompt := buildApplyPrompt(st, s, verifyNote, opts)
			snap := snapshotTree(st.Root)
			start := time.Now()
			output, runErr := ag.RunLive(prompt, st.Root, cfg.AgentTimeout, out)
			end := time.Now()
			if opts.flow {
				outcome, ok = flowApplyOutcome(st, cfg, s, output, runErr, opts, out, errOut)
			} else {
				outcome, ok = applyOutcome(st, cfg, s.ID(), runErr, opts, out, errOut)
			}
			changed = changedSince(st.Root, snap)
			recordApplyJournal(st, s.ID(), ag.Name, journalModel, prompt, start, end, false, "", changed, outcome, ok)
		}
		fmt.Fprintf(out, "\n%s: %s\n", s.ID(), outcome)
		// Standalone apply still inspects drift after failed runs. Flow stops
		// at the failed gate instead of launching a post-apply review agent.
		if ok || !opts.flow {
			affected = append(affected, trackCoverage(out, st, cfg, s.ID(), changed, ok)...)
		}
		results = append(results, result{s.ID(), outcome, ok, changed})
	}
	failed := 0
	for _, r := range results {
		if !r.ok {
			failed++
		}
	}
	if len(results) > 1 {
		fmt.Fprintln(out, "\nSummary:")
		for _, r := range results {
			fmt.Fprintf(out, "  %-10s %s\n", r.id, r.outcome)
		}
	}
	// Independent acceptance review (FEAT-108): advisory, after success and
	// before drift review. Never changes an apply outcome.
	if len(results) > 0 {
		changedByID := map[string][]string{}
		var accepted []Spec
		for _, r := range results {
			if r.ok {
				changedByID[r.id] = r.changed
				if s := st.Get(r.id); s != nil {
					accepted = append(accepted, *s)
				}
			}
		}
		if len(accepted) > 0 {
			if ars := maybeAcceptanceReview(in, out, errOut, st, cfg, accepted, func(id string) []string {
				return sortedChanged(changedByID[id])
			}, "verification passed", opts); len(ars) > 0 {
				fmt.Fprintln(out)
			}
		}
	}
	// The drift check isn't optional: other specs covering files the run
	// changed get reviewed against the diff. Verified stamping is
	// automatic; a stale-verdict rewrite still confirms per drift
	// --review's contract (or applies under --yes/configured auto-apply).
	if !opts.NoReview && cfg.DriftReview != "none" && len(affected) > 0 {
		if g := loadGit(st.Root); g != nil {
			stale, _, _ := g.SystemDrift(st, cfg)
			want := map[string]bool{}
			for _, id := range affected {
				want[id] = true
			}
			var toReview []*driftInfo
			for _, d := range stale {
				if want[d.Spec.ID()] {
					toReview = append(toReview, d)
				}
			}
			if len(toReview) > 0 {
				fmt.Fprintf(out, "\nReviewing %d spec(s) covering files this run changed…\n", len(toReview))
				if err := reviewDrift(in, out, errOut, st, cfg, g, toReview, opts.Yes || cfg.DriftReview == "auto"); err != nil {
					fmt.Fprintf(errOut, "%v\n", err)
				}
			}
		}
	}
	if failed > 0 {
		if opts.flow && len(results) == 1 {
			return errors.New(results[0].outcome)
		}
		var ids []string
		for _, r := range results {
			if !r.ok {
				ids = append(ids, r.id)
			}
		}
		return fmt.Errorf("%d of %d spec(s) not implemented: %s", failed, len(results), strings.Join(ids, ", "))
	}
	return nil
}

// applyVerifyNote builds the verification and existing-drift guidance added
// to every apply prompt. It is computed after pre-apply hooks so their edits
// and any drift they caused are reflected accurately.
func applyVerifyNote(st Store, cfg Config) string {
	note := ""
	if len(cfg.Verify) > 0 {
		note = "\n- Before finishing, run the repo verification commands — all must pass: " +
			strings.Join(verifyCommands(cfg.Verify), "; ")
	}
	// FEAT-012: tell the agent which specs are already possibly stale
	if g := loadGit(st.Root); g != nil {
		if stale, _, _ := g.SystemDrift(st, cfg); len(stale) > 0 {
			var parts []string
			for _, d := range stale {
				parts = append(parts, fmt.Sprintf("%s (%s)", d.Spec.ID(), strings.Join(d.Files, ", ")))
			}
			note += "\n- These specs may already be out of date — code they cover changed since they were last updated: " +
				strings.Join(parts, "; ") + ". If your work touches these areas, check them and bring them up to date."
		}
	}
	return note
}

// applyOutcome judges one agent run by the spec's status on disk and the
// verify commands — not by the agent's exit code. ok is true only when the
// spec reached implemented (and verify passed, if configured).
func applyOutcome(st Store, cfg Config, id string, runErr error, opts applyOpts, out, errOut io.Writer) (string, bool) {
	var timeout *agentTimeoutError
	timedOut := errors.As(runErr, &timeout)
	if runErr != nil && !timedOut {
		return "failed: " + runErr.Error(), false
	}
	s := st.Get(id)
	if s == nil {
		return "not implemented: spec no longer found after the agent run", false
	}
	if s.Status() != "implemented" {
		if timedOut {
			return fmt.Sprintf("timed out after %ds (status still %s)", timeout.Secs, s.Status()), false
		}
		return fmt.Sprintf("not implemented: agent finished but %s is still %s", id, s.Status()), false
	}
	if err := verifyApply(st, cfg, id, opts, out, errOut); err != nil {
		return "verify failed: " + err.Error(), false
	}
	if timedOut {
		return fmt.Sprintf("implemented (warning: agent timed out after %ds, but had already finished)", timeout.Secs), true
	}
	return "implemented", true
}

func verifyApply(st Store, cfg Config, id string, opts applyOpts, out, errOut io.Writer) error {
	if opts.NoVerify || (len(cfg.Verify) == 0 && cfg.VerifyErr == nil) {
		return nil
	}
	fmt.Fprintf(out, "\nVerifying %s…\n", id)
	return runVerify(st.Root, cfg, out, errOut)
}

func buildApplyPrompt(st Store, s Spec, verifyNote string, opts applyOpts) string {
	if opts.flow {
		return flowApplyPrompt(st, s, verifyNote)
	}
	return applyPrompt(st, s, verifyNote)
}

func printApplyPrompt(out io.Writer, st Store, s Spec, verifyNote string, opts applyOpts) {
	fmt.Fprintf(out, "# ---- apply prompt for %s ----\n\n%s\n\n", s.ID(), buildApplyPrompt(st, s, verifyNote, opts))
}

func cmdDraftFeature(out, errOut io.Writer, title string) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	template, custom, err := specTemplate(st.Root, "feature", title)
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	ag, aerr := resolveAgentFor(cfg, designAgent)
	if aerr != nil {
		fmt.Fprintln(errOut, "warning:", aerr, "— falling back to heuristic draft")
	}
	if ag != nil {
		prompt := fmt.Sprintf(draftPromptFmt, title,
			template, repoContext(st, 50))
		fmt.Fprintf(out, "Drafting %q via %s…\n", title, ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			fmt.Fprintln(errOut, "warning:", err, "— falling back to heuristic draft")
		} else {
			body := bodyFromAgentOutput(output)
			if !strings.Contains(body, "# ") {
				fmt.Fprintln(errOut, "warning: agent returned no markdown body — falling back to heuristic draft")
				dumpAgentOutput(errOut, output)
			} else {
				s, err := st.Create("feature", title, body, nil)
				if err != nil {
					return err
				}
				fmt.Fprintln(out, "Drafted", s.Path, "via", ag.Name)
				return nil
			}
		}
	}
	if custom {
		s, err := st.Create("feature", title, template, nil)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Drafted", s.Path)
		return nil
	}
	// Offline fallback: infer relevant requirements by matching
	// title keywords against requirement text in project specs.
	words := map[string]bool{}
	for _, w := range regexp.MustCompile(`[a-z0-9]+`).FindAllString(strings.ToLower(title), -1) {
		words[w] = true
	}
	var reqs []string
	for _, s := range st.Specs() {
		if s.Type() != "project" {
			continue
		}
		for _, line := range strings.Split(s.Body, "\n") {
			m := reqPattern.FindString(line)
			if m == "" {
				continue
			}
			for w := range words {
				if len(w) > 3 && strings.Contains(strings.ToLower(line), w) {
					reqs = append(reqs, m)
					break
				}
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n## Summary\n\nTODO: generated draft — expand this summary.\n\n", title)
	b.WriteString("## Motivation\n\nTODO\n\n## Requirements\n\nAddresses:")
	if len(reqs) == 0 {
		b.WriteString(" TODO (no matching requirements detected)")
	} else {
		b.WriteString(" " + strings.Join(reqs, ", "))
	}
	b.WriteString("\n\n## Design\n\nTODO\n\n## Acceptance Criteria\n\n- [ ] TODO\n")
	s, err := st.Create("feature", title, b.String(), nil)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Drafted", s.Path)
	if len(reqs) > 0 {
		fmt.Fprintln(out, "Linked requirements:", strings.Join(reqs, ", "))
	}
	return nil
}

// cmdAccept marks specs accepted — the human approval that lets bare
// `spec apply` run them (FEAT-040). Per-id problems are reported and
// skipped; the exit is non-zero naming the count. Configured pre-accept
// hooks run after structural eligibility filtering but before placeholder
// validation and status writes, so approval uses the hook-prepared content.
func cmdAccept(out, errOut io.Writer, ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec accept <id>...")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	failed := 0
	var candidates []string
	for _, id := range ids {
		s := st.Get(id)
		switch {
		case s == nil:
			fmt.Fprintf(out, "%s: no such spec\n", id)
			failed++
		case s.Archived:
			fmt.Fprintf(out, "%s: archived — spec unarchive %s first\n", id, id)
			failed++
		case s.IsIdea():
			fmt.Fprintf(out, "%s: an idea — spec promote %s <type> first\n", id, id)
			failed++
		case !cfg.ValidStatusFor(s.Type(), "accepted"):
			fmt.Fprintf(out, "%s: %s specs have no 'accepted' status in this repo's config\n", id, s.Type())
			failed++
		case s.Status() == "accepted":
			fmt.Fprintf(out, "%s: already accepted\n", id)
		case cfg.IsDone(s.Status()) || s.Status() == "implemented":
			fmt.Fprintf(out, "%s: %s — can't accept a finished spec\n", id, s.Status())
			failed++
		default:
			candidates = append(candidates, id)
		}
	}

	if len(candidates) > 0 {
		if err := runPreAcceptHooks(st, cfg, candidates, out, errOut); err != nil {
			return err
		}
	}

	for _, id := range candidates {
		s := st.Get(id)
		switch {
		case s == nil:
			fmt.Fprintf(out, "%s: removed by pre-accept hook\n", id)
			failed++
		case s.Archived:
			fmt.Fprintf(out, "%s: archived by pre-accept hook — can't accept\n", id)
			failed++
		case s.IsIdea():
			fmt.Fprintf(out, "%s: an idea after pre-accept hook — can't accept\n", id)
			failed++
		case !cfg.ValidStatusFor(s.Type(), "accepted"):
			fmt.Fprintf(out, "%s: %s specs have no 'accepted' status in this repo's config\n", id, s.Type())
			failed++
		case s.Status() == "accepted":
			fmt.Fprintf(out, "%s: already accepted\n", id)
		case cfg.IsDone(s.Status()) || s.Status() == "implemented":
			fmt.Fprintf(out, "%s: %s — can't accept a finished spec\n", id, s.Status())
			failed++
		default:
			if findings := unresolvedPlaceholders(s.Body); len(findings) > 0 {
				fmt.Fprintf(out, "%s: unresolved template placeholder(s) — fix them before accepting:%s\n", id, formatPlaceholderFindings(findings))
				failed++
				continue
			}
			prev := s.Status()
			if err := setSpecMeta(s, map[string][]string{"status": {"accepted"}}); err != nil {
				fmt.Fprintf(out, "%s: %v\n", id, err)
				failed++
				continue
			}
			fmt.Fprintf(out, "%s: %s → accepted\n", id, prev)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d spec(s) not accepted", failed)
	}
	return nil
}
