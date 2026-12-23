package cmdconfig

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

// preset is a named config fragment. Values preserve their config spelling.
type preset struct {
	Name        string
	Description string
	Values      []config.ConfigValue
	Source      string // built-in, repo, or global
	// Scaffolds and FactHints are populated only by built-in presets; repo and
	// global preset files stay flat config fragments (FEAT-115).
	Scaffolds []scaffold
	FactHints []factHint
}

// scaffold is a file a preset writes at init time when it is missing.
type scaffold struct {
	Path       string
	Body       string
	Executable bool
	Gate       string // config key that must be eligible; empty always writes
}

// factHint seeds a commented example into .spec/facts.yml without clobbering
// an existing fact.
type factHint struct {
	Key   string
	Value string
}

// PresetKeys is the default key set `preset save` captures.
var PresetKeys = []string{"build", "verify", "pre_commit", "clean", "deploy", "audit", "skills"}

// PresetRiskyKeys require --include-risky to apply: destructive, external, or
// automation-enabling keys, matching spec config suggest's opt-in classes.
var PresetRiskyKeys = map[string]bool{
	"clean": true, "deploy": true, "release": true,
	"agent": true, "agent_cmd": true,
}

var builtinPresets = map[string]preset{
	"orbit": {
		Name:        "orbit",
		Description: "Orbit static app — spec check plus a scripts/deploy.sh shim to the fact-driven orbit-deploy helper (facts: orbit_dest, orbit_sources, orbit_stamp)",
		Values: []config.ConfigValue{
			{Key: "skills", Value: "[orbit-html-apps]"},
			{Key: "verify", Value: "[spec check]"},
			{Key: "deploy", Value: "[scripts/deploy.sh]"},
		},
		Scaffolds: []scaffold{deployShim},
		FactHints: []factHint{
			{"orbit_dest", `"Games/My App"`},
			{"orbit_sources", `["app.orbit","assets"]`},
			{"orbit_stamp", `app.orbit`},
		},
		Source: "built-in",
	},
	"orbit-vite": {
		Name:        "orbit-vite",
		Description: "Orbit Vite app — build to dist/, then deploy the build output via the scripts/deploy.sh shim",
		Values: []config.ConfigValue{
			{Key: "skills", Value: "[orbit-html-apps]"},
			{Key: "build", Value: "[npm run build]"},
			{Key: "verify", Value: "[npm test, npm run build]"},
			{Key: "deploy", Value: "[scripts/deploy.sh]"},
		},
		Scaffolds: []scaffold{deployShim},
		FactHints: []factHint{
			{"orbit_dest", `"Games/My App"`},
			{"orbit_sources", `["dist"]`},
		},
		Source: "built-in",
	},
	"astro": {
		Name:        "astro",
		Description: "Astro static site — build with the package manager and deploy to Netlify",
		Values: []config.ConfigValue{
			{Key: "build", Value: "[npm run build]"},
			{Key: "verify", Value: "[npm run build, spec validate, spec check]"},
			{Key: "deploy", Value: "[npx netlify-cli deploy --prod]"},
		},
		Source: "built-in",
	},
	"go": {
		Name:        "go",
		Description: "Go module — build, test, vet, and clean the package tree",
		Values: []config.ConfigValue{
			{Key: "build", Value: "[go build ./...]"},
			{Key: "verify", Value: "[go test ./..., go vet ./...]"},
			{Key: "pre_commit", Value: "[go vet ./...]"},
			{Key: "clean", Value: "[go clean]"},
		},
		Source: "built-in",
	},
	"python": {
		Name:        "python",
		Description: "Python project on uv — sync, ruff, and pytest; clean the virtualenv and caches",
		Values: []config.ConfigValue{
			{Key: "build", Value: "[uv sync]"},
			{Key: "verify", Value: "[uv run ruff check ., uv run pytest]"},
			{Key: "pre_commit", Value: "[uv run ruff check .]"},
			{Key: "clean", Value: "[rm -rf .venv, rm -rf .pytest_cache, rm -rf .ruff_cache]"},
		},
		Source: "built-in",
	},
}

// deployShim is the portable 2-line shim every orbit preset deploys through.
var deployShim = scaffold{
	Path: "scripts/deploy.sh",
	Body: "#!/usr/bin/env bash\n" +
		"# Portable shim to the shared, fact-driven Orbit deploy front-end.\n" +
		"# Deploy intent lives in .spec/facts.yml: orbit_dest, orbit_sources, orbit_stamp.\n" +
		`exec "$HOME/.config/spec/skills/orbit-files/bin/orbit-deploy" "$@"` + "\n",
	Executable: true,
	Gate:       "deploy",
}

func cmdConfigPreset(out, errOut io.Writer, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: spec config preset [list|show|apply|save] ...")
	}
	switch args[0] {
	case "list":
		return cmdPresetList(out, args[1:])
	case "show":
		if len(args) != 2 {
			return fmt.Errorf("usage: spec config preset show <name>")
		}
		return cmdPresetShow(out, args[1])
	case "apply":
		return cmdPresetApply(out, args[1:])
	case "save":
		return cmdPresetSave(out, args[1:])
	default:
		return fmt.Errorf("usage: spec config preset [list|show|apply|save] ...")
	}
}

// loadPreset resolves name across repo, global, then built-in scopes.
func loadPreset(root, name string) (*preset, error) {
	candidates := []struct{ path, source string }{
		{filepath.Join(root, repo.ConfigDir, "presets", name+".yml"), "repo"},
		{filepath.Join(config.PresetDir(), name+".yml"), "global"},
	}
	for _, c := range candidates {
		if c.path == "" {
			continue
		}
		if _, err := os.Stat(c.path); err != nil {
			continue
		}
		p, err := parsePresetFile(c.path, c.source)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	if p, ok := builtinPresets[name]; ok {
		cp := p
		return &cp, nil
	}
	return nil, fmt.Errorf("unknown preset %q (see: spec config preset list)", name)
}

func parsePresetFile(path, source string) (*preset, error) {
	vals, err := config.ParseConfigFragment(path)
	if err != nil {
		return nil, err
	}
	p := &preset{Source: source}
	for _, v := range vals {
		switch v.Key {
		case "name":
			p.Name = config.Unquote(v.Value)
		case "description":
			p.Description = config.Unquote(v.Value)
		default:
			if !config.KnownConfigKey(v.Key) {
				return nil, fmt.Errorf("%s: unknown config key %q", path, v.Key)
			}
			p.Values = append(p.Values, v)
		}
	}
	if p.Name == "" {
		p.Name = strings.TrimSuffix(filepath.Base(path), ".yml")
	}
	if len(p.Values) == 0 {
		return nil, fmt.Errorf("%s: preset sets no config keys", path)
	}
	return p, nil
}

func cmdPresetList(out io.Writer, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: spec config preset list")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	return listPresets(out, st.Root)
}

// listPresets prints repo (when root is set), global, and built-in presets.
// An empty root skips repo presets — spec init --preset lists before a repo
// may exist.
func listPresets(out io.Writer, root string) error {
	type entry struct{ source, description string }
	found := map[string]entry{}
	for name, p := range builtinPresets {
		found[name] = entry{p.Source, p.Description}
	}
	repoDir := ""
	if root != "" {
		repoDir = filepath.Join(root, repo.ConfigDir, "presets")
	}
	for _, dir := range []struct{ path, source string }{
		{repoDir, "repo"},
		{config.PresetDir(), "global"},
	} {
		if dir.path == "" {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(dir.path, "*.yml"))
		sort.Strings(matches)
		for _, path := range matches {
			p, err := parsePresetFile(path, dir.source)
			if err != nil {
				fmt.Fprintf(out, "  %-16s [%s] invalid: %v\n", strings.TrimSuffix(filepath.Base(path), ".yml"), dir.source, err)
				continue
			}
			found[p.Name] = entry{dir.source, p.Description}
		}
	}
	if len(found) == 0 {
		fmt.Fprintln(out, "No presets defined.")
		return nil
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		e := found[name]
		fmt.Fprintf(out, "  %-16s %-10s %s\n", name, "["+e.source+"]", e.description)
	}
	return nil
}

func cmdPresetShow(out io.Writer, name string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	p, err := loadPreset(st.Root, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s  [%s]\n", p.Name, p.Source)
	if p.Description != "" {
		fmt.Fprintf(out, "%s\n", p.Description)
	}
	for _, v := range p.Values {
		risk := "applies"
		if PresetRiskyKeys[v.Key] {
			risk = "needs --include-risky"
		}
		fmt.Fprintf(out, "  %-14s %-24s (%s)\n", v.Key+":", v.Value, risk)
	}
	return nil
}

func cmdPresetApply(out io.Writer, args []string) error {
	includeRisky, force, global := false, false, false
	name := ""
	for _, a := range args {
		switch a {
		case "--include-risky":
			includeRisky = true
		case "--force":
			force = true
		case "--global":
			global = true
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("usage: spec config preset apply <name> [--include-risky] [--force] [--global]")
			}
			name = a
		}
	}
	if name == "" {
		return fmt.Errorf("usage: spec config preset apply <name> [--include-risky] [--force] [--global]")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	p, err := loadPreset(st.Root, name)
	if err != nil {
		return err
	}
	target := config.RepoConfigPath(st.Root)
	if global {
		target = config.GlobalConfigPath()
		if target == "" {
			return fmt.Errorf("cannot determine home directory")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
	}
	vals, notes := normalizePresetValues(st.Root, p.Values)
	for _, note := range notes {
		fmt.Fprintln(out, "note:", note)
	}

	eligible, _ := partitionPresetValues(out, vals, name, "spec config preset apply", includeRisky)
	if len(eligible) == 0 {
		fmt.Fprintln(out, "No eligible keys to apply.")
		if len(p.Scaffolds) > 0 {
			fmt.Fprintln(out, "This preset also scaffolds files; apply everything with: spec init --preset "+name+" --include-risky")
		}
		return nil
	}
	applied, skipped, err := config.ApplyConfigValues(target, eligible, force, "applied by spec config preset "+p.Name)
	if err != nil {
		return err
	}
	if len(applied) > 0 {
		fmt.Fprintf(out, "Applied %d key(s) from preset %s to %s: %s\n", len(applied), p.Name, target, strings.Join(applied, ", "))
	}
	if len(skipped) > 0 {
		fmt.Fprintf(out, "Left existing key(s) untouched (use --force to replace): %s\n", strings.Join(skipped, ", "))
	}
	if len(p.Scaffolds) > 0 {
		fmt.Fprintln(out, "This preset also scaffolds files; run spec init --preset "+name+" to write them.")
	}
	fmt.Fprintln(out, "Configuration only — no build, clean, deploy, or skill install was run.")
	return nil
}

// partitionPresetValues splits values into those to apply and those held back
// by risk gating, reporting the skipped risky keys. caller is the command name
// used in the remediation hint.
func partitionPresetValues(out io.Writer, vals []config.ConfigValue, name, caller string, includeRisky bool) (eligible []config.ConfigValue, skippedRisk []string) {
	for _, v := range vals {
		if PresetRiskyKeys[v.Key] && !includeRisky {
			fmt.Fprintf(out, "Skipped higher-risk key %s; include with %s %s --include-risky\n", v.Key, caller, name)
			skippedRisk = append(skippedRisk, v.Key)
			continue
		}
		eligible = append(eligible, v)
	}
	return eligible, skippedRisk
}

// normalizePresetValues rewrites npm-family command lists to the repo's
// pinned package manager, reusing spec config suggest's normalization.
// applyInitPreset runs the preset half of `spec init --preset` (FEAT-115):
// apply config keys, write missing scaffolds, seed missing fact hints.
func applyInitPreset(out io.Writer, opts initOptions) error {
	root := "."
	p, err := loadPreset(root, opts.Preset)
	if err != nil {
		return err
	}
	vals, notes := normalizePresetValues(root, p.Values)
	for _, note := range notes {
		fmt.Fprintln(out, "note:", note)
	}
	eligible, skippedRisk := partitionPresetValues(out, vals, p.Name, "spec init --preset", opts.IncludeRisky)
	if len(eligible) > 0 {
		target := config.RepoConfigPath(root)
		applied, skipped, err := config.ApplyConfigValues(target, eligible, opts.Force, "applied by spec init --preset "+p.Name)
		if err != nil {
			return err
		}
		if len(applied) > 0 {
			fmt.Fprintf(out, "Applied %d key(s) from preset %s: %s\n", len(applied), p.Name, strings.Join(applied, ", "))
		}
		if len(skipped) > 0 {
			fmt.Fprintf(out, "Left existing key(s) untouched (use --force to replace): %s\n", strings.Join(skipped, ", "))
		}
	}
	gated := map[string]bool{}
	for _, k := range skippedRisk {
		gated[k] = true
	}
	if err := writePresetScaffolds(out, root, p, opts, gated); err != nil {
		return err
	}
	if err := seedFactHints(out, root, p.FactHints); err != nil {
		return err
	}
	return nil
}

// writePresetScaffolds writes each scaffold that is missing. An existing file
// is kept unless force is set.
func writePresetScaffolds(out io.Writer, root string, p *preset, opts initOptions, gated map[string]bool) error {
	for _, sc := range p.Scaffolds {
		if sc.Gate != "" && gated[sc.Gate] {
			fmt.Fprintf(out, "skipped %s (preset key %s is gated)\n", sc.Path, sc.Gate)
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(sc.Path))
		if _, err := os.Stat(path); err == nil && !opts.Force {
			fmt.Fprintf(out, "kept existing %s (use --force to replace)\n", sc.Path)
			continue
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if sc.Executable {
			mode = 0o755
		}
		if err := os.WriteFile(path, []byte(sc.Body), mode); err != nil {
			return err
		}
		fmt.Fprintf(out, "created %s\n", sc.Path)
	}
	return nil
}

// seedFactHints appends commented hint lines for facts that have no
// uncommented value. It never overwrites an existing fact.
func seedFactHints(out io.Writer, root string, hints []factHint) error {
	if len(hints) == 0 {
		return nil
	}
	path := repo.FactsPath(root)
	existing := map[string]bool{}
	for _, f := range repo.ReadFacts(path) {
		existing[f.Key] = true
	}
	var added []string
	var buf strings.Builder
	for _, h := range hints {
		if existing[h.Key] {
			continue
		}
		fmt.Fprintf(&buf, "# %s: %s\n", h.Key, h.Value)
		added = append(added, h.Key)
		existing[h.Key] = true
	}
	if len(added) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteString(buf.String()); err != nil {
		return err
	}
	fmt.Fprintf(out, "Added fact hints to .spec/facts.yml: %s\n", strings.Join(added, ", "))
	return nil
}

func normalizePresetValues(root string, vals []config.ConfigValue) ([]config.ConfigValue, []string) {
	var sugs []suggestion
	for _, v := range vals {
		if config.ParseList(v.Value) == nil {
			continue
		}
		sugs = append(sugs, suggestion{key: v.Key, value: v.Value})
	}
	if len(sugs) == 0 {
		return vals, nil
	}
	notes := normalizePMCommands(root, sugs)
	byKey := map[string]string{}
	for _, s := range sugs {
		byKey[s.key] = s.value
	}
	outVals := make([]config.ConfigValue, len(vals))
	copy(outVals, vals)
	for i := range outVals {
		if v, ok := byKey[outVals[i].Key]; ok {
			outVals[i].Value = v
		}
	}
	return outVals, notes
}

func cmdPresetSave(out io.Writer, args []string) error {
	global, force := false, false
	name := ""
	keysArg := ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--global":
			global = true
		case a == "--force":
			force = true
		case a == "--keys":
			if i+1 >= len(args) {
				return fmt.Errorf("--keys needs a comma-separated list")
			}
			i++
			keysArg = args[i]
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("usage: spec config preset save <name> [--keys k1,k2] [--global] [--force]")
		default:
			if name != "" {
				return fmt.Errorf("usage: spec config preset save <name> [--keys k1,k2] [--global] [--force]")
			}
			name = a
		}
	}
	if name == "" {
		return fmt.Errorf("usage: spec config preset save <name> [--keys k1,k2] [--global] [--force]")
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return fmt.Errorf("invalid preset name %q", name)
	}
	keys := PresetKeys
	if keysArg != "" {
		keys = strings.Split(keysArg, ",")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	var vals []config.ConfigValue
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !config.KnownConfigKey(k) {
			return fmt.Errorf("unknown config key %q", k)
		}
		value := configuredValue(cfg, k)
		if k == "skills" && len(cfg.Skills) > 0 {
			value = config.FormatScalarList(cfg.Skills)
		}
		if value == "" {
			continue
		}
		vals = append(vals, config.ConfigValue{Key: k, Value: value})
	}
	if len(vals) == 0 {
		return fmt.Errorf("nothing to save — none of the selected keys are set in this repo")
	}
	dir := filepath.Join(st.Root, repo.ConfigDir, "presets")
	if global {
		dir = config.PresetDir()
		if dir == "" {
			return fmt.Errorf("cannot determine home directory")
		}
	}
	path := filepath.Join(dir, name+".yml")
	if _, err := os.Stat(path); err == nil && !force {
		return fmt.Errorf("%s already exists (use --force to overwrite)", path)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "name: %s\n", name)
	fmt.Fprintf(&b, "description: Saved from %s\n", st.Root)
	fmt.Fprintln(&b)
	for _, v := range vals {
		fmt.Fprintf(&b, "%s: %s\n", v.Key, v.Value)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "Wrote %s (%d key(s): %s)\n", path, len(vals), strings.Join(keysOf(vals), ", "))
	return nil
}

func keysOf(vals []config.ConfigValue) []string {
	keys := make([]string, len(vals))
	for i, v := range vals {
		keys[i] = v.Key
	}
	return keys
}
