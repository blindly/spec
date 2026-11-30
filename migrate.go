package main

// spec migrate — named convention migrations (ported from `inv migrate`).
// Each migration is an audit+apply pair: `spec migrate` bare audits every
// known migration against this repo; `spec migrate <name>` fixes it.
// spec check detects convention drift; this is the fix side.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type migrateOpts struct {
	dryRun bool
	verify bool
}

type migration struct {
	name    string
	summary string
	// audit reports issues the migration would fix. Empty = clean;
	// error = not applicable to this repo (the reason is the message).
	audit func(root string) ([]string, error)
	apply func(root string, opts migrateOpts, out, errOut io.Writer) error
}

var migrations = []migration{
	{"pnpm", "migrate a JS repo to pnpm — drop foreign lockfiles, pin packageManager, block npm", pnpmAudit, pnpmApply},
	{"yarn-berry", "migrate yarn 1.x to berry via corepack", yarnBerryAudit, yarnBerryApply},
}

func findMigration(name string) *migration {
	for i := range migrations {
		if migrations[i].name == name {
			return &migrations[i]
		}
	}
	return nil
}

func cmdMigrate(out, errOut io.Writer, args []string) error {
	// cwd, not mustStore — migrations fix repo conventions and must run
	// in repos that aren't spec-managed yet.
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	var opts migrateOpts
	opts.verify = true
	var name string
	for _, a := range args {
		switch a {
		case "--dry-run":
			opts.dryRun = true
		case "--no-verify":
			opts.verify = false
		case "--verify":
			opts.verify = true
		default:
			if name != "" {
				return fmt.Errorf("unexpected argument %q", a)
			}
			name = a
		}
	}

	if name == "" {
		fmt.Fprintln(out, "spec migrate — named convention migrations")
		for _, m := range migrations {
			issues, err := m.audit(root)
			switch {
			case err != nil:
				fmt.Fprintf(out, "  %-12s n/a (%s)\n", m.name, err)
			case len(issues) == 0:
				fmt.Fprintf(out, "  %-12s clean\n", m.name)
			default:
				fmt.Fprintf(out, "  %-12s %d issue(s) — %s\n", m.name, len(issues), strings.Join(issues, ", "))
			}
		}
		fmt.Fprintln(out, "spec migrate <name> applies; --dry-run previews.")
		return nil
	}

	m := findMigration(name)
	if m == nil {
		var names []string
		for _, mm := range migrations {
			names = append(names, mm.name)
		}
		return fmt.Errorf("unknown migration %q (known: %s)", name, strings.Join(names, ", "))
	}
	return m.apply(root, opts, out, errOut)
}

// ── pnpm ─────────────────────────────────────────────────────────────────

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

func dirExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

var foreignLockfiles = []string{"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "bun.lock", "bun.lockb"}

// pkgJSON is package.json as an order-agnostic map — edits preserve
// unknown fields, key order follows encoding/json (sorted).
type pkgJSON map[string]any

func readPkg(root string) (pkgJSON, error) {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return nil, fmt.Errorf("no package.json")
	}
	var pkg pkgJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("unreadable package.json: %w", err)
	}
	return pkg, nil
}

func (p pkgJSON) write(root string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "package.json"), append(data, '\n'), 0o644)
}

func (p pkgJSON) scripts() map[string]any {
	if s, ok := p["scripts"].(map[string]any); ok {
		return s
	}
	return nil
}

func (p pkgJSON) deps() []string {
	var out []string
	for _, k := range []string{"dependencies", "devDependencies"} {
		if d, ok := p[k].(map[string]any); ok {
			for name := range d {
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// pnpmHealth mirrors inv's _pm_health: on-disk package-manager state.
type pnpmHealth struct {
	pkg       pkgJSON
	pm        string
	locks     []string
	blocked   bool
	lockState string // "no-pnpm-lock" | "stale" | "ok"
	missing   []string
	nm        string // "none" | "pnpm" | "npm"
}

func readPnpmHealth(root string) (*pnpmHealth, error) {
	pkg, err := readPkg(root)
	if err != nil {
		return nil, err
	}
	h := &pnpmHealth{pkg: pkg, lockState: "no-pnpm-lock", nm: "none"}
	if pm, ok := pkg["packageManager"].(string); ok {
		h.pm = pm
	}
	for _, lf := range append([]string{"pnpm-lock.yaml"}, foreignLockfiles...) {
		if fileExists(filepath.Join(root, lf)) {
			h.locks = append(h.locks, lf)
		}
	}
	if s := pkg.scripts(); s != nil {
		if pre, ok := s["preinstall"].(string); ok {
			h.blocked = strings.Contains(pre, "only-allow")
		}
	}
	lockPath := filepath.Join(root, "pnpm-lock.yaml")
	if data, err := os.ReadFile(lockPath); err == nil {
		importers := string(data[:min(20000, len(data))])
		if i := strings.Index(importers, "\npackages:"); i >= 0 {
			importers = importers[:i]
		}
		importers = strings.ReplaceAll(importers, "'", "")
		for _, dep := range pkg.deps() {
			re := regexp.MustCompile(`(?m)^\s{2,8}` + regexp.QuoteMeta(dep) + `:`)
			if !re.MatchString(importers) {
				h.missing = append(h.missing, dep)
			}
		}
		if len(h.missing) > 0 {
			h.lockState = "stale"
		} else {
			h.lockState = "ok"
		}
	}
	nm := filepath.Join(root, "node_modules")
	if dirExists(nm) {
		if fileExists(filepath.Join(nm, ".modules.yaml")) {
			h.nm = "pnpm"
		} else {
			h.nm = "npm"
		}
	}
	return h, nil
}

func pnpmAudit(root string) ([]string, error) {
	h, err := readPnpmHealth(root)
	if err != nil {
		return nil, err
	}
	var issues []string
	if !strings.HasPrefix(h.pm, "pnpm@") {
		issues = append(issues, "pin packageManager")
	}
	var foreign []string
	for _, lf := range h.locks {
		if lf != "pnpm-lock.yaml" {
			foreign = append(foreign, lf)
		}
	}
	if len(foreign) > 0 {
		issues = append(issues, "remove "+strings.Join(foreign, ", "))
	}
	if !h.blocked {
		issues = append(issues, "block npm")
	}
	switch {
	case h.lockState == "no-pnpm-lock":
		issues = append(issues, "create pnpm-lock.yaml")
	case len(h.missing) > 0:
		issues = append(issues, "stale lockfile (missing: "+strings.Join(h.missing, ", ")+")")
	}
	if h.nm == "npm" {
		issues = append(issues, "reinstall node_modules")
	}
	return issues, nil
}

func pnpmVersion() string {
	out, err := exec.Command("pnpm", "--version").Output()
	if v := strings.TrimSpace(string(out)); err == nil && v != "" {
		return v
	}
	return "10.33.0"
}

// pnpmFixJSON applies the package.json edits (pin + only-allow
// preinstall). Returns the action descriptions — pure, testable.
func pnpmFixJSON(pkg pkgJSON) []string {
	var actions []string
	pm := "pnpm@" + pnpmVersion()
	if pkg["packageManager"] != pm {
		pkg["packageManager"] = pm
		actions = append(actions, "packageManager: "+pm)
	}
	s, _ := pkg["scripts"].(map[string]any)
	if s == nil {
		s = map[string]any{}
		pkg["scripts"] = s
	}
	pre, _ := s["preinstall"].(string)
	if !strings.Contains(pre, "only-allow") {
		if pre != "" {
			pre += " && "
		}
		s["preinstall"] = pre + "npx only-allow pnpm"
		actions = append(actions, "preinstall: "+s["preinstall"].(string))
	}
	return actions
}

func pnpmApply(root string, opts migrateOpts, out, errOut io.Writer) error {
	h, err := readPnpmHealth(root)
	if err != nil {
		return err
	}
	issues, err := pnpmAudit(root)
	if err != nil {
		return err
	}
	if len(issues) == 0 {
		fmt.Fprintln(out, "Already on pnpm — nothing to do.")
		return nil
	}
	fmt.Fprintf(out, "%d issue(s): %s\n", len(issues), strings.Join(issues, ", "))

	pkg := h.pkg
	for _, lf := range foreignLockfiles {
		path := filepath.Join(root, lf)
		if fileExists(path) {
			fmt.Fprintf(out, "── remove %s\n", lf)
			if !opts.dryRun {
				os.Remove(path)
			}
		}
	}
	for _, a := range pnpmFixJSON(pkg) {
		fmt.Fprintf(out, "── %s\n", a)
	}
	if opts.dryRun {
		fmt.Fprintln(out, "── pnpm install")
		if opts.verify && pkg.scripts()["build"] != nil {
			fmt.Fprintln(out, "── pnpm run build (verify)")
		}
		fmt.Fprintln(out, "Dry run — no changes written.")
		return nil
	}
	if err := pkg.write(root); err != nil {
		return err
	}

	fmt.Fprintln(out, "── pnpm install")
	var combined bytes.Buffer
	cmd := exec.Command("pnpm", "install")
	cmd.Dir = root
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	if err := cmd.Run(); err != nil {
		s := combined.String()
		if len(s) > 2000 {
			s = s[len(s)-2000:]
		}
		fmt.Fprint(errOut, s)
		return fmt.Errorf("pnpm install failed — fix and rerun migrate: %w", err)
	}
	output := combined.String()
	if len(output) > 2000 {
		output = output[len(output)-2000:]
	}
	fmt.Fprint(out, output)

	// Approve build scripts pnpm ignored (parsed from its own output).
	if m := regexp.MustCompile(`(?s)Ignored build scripts:(.*?)Run "pnpm`).FindStringSubmatch(combined.String()); m != nil {
		names := map[string]bool{}
		for _, tok := range regexp.MustCompile(`[@\w][\w./-]*@[\d][\w.-]*`).FindAllString(m[1], -1) {
			if i := strings.LastIndex(tok, "@"); i > 0 {
				names[tok[:i]] = true
			}
		}
		pnpmCfg, _ := pkg["pnpm"].(map[string]any)
		if pnpmCfg == nil {
			pnpmCfg = map[string]any{}
			pkg["pnpm"] = pnpmCfg
		}
		var approved []string
		if raw, ok := pnpmCfg["onlyBuiltDependencies"].([]any); ok {
			for _, n := range raw {
				if s, ok := n.(string); ok {
					approved = append(approved, s)
					names[s] = false
				}
			}
		}
		var added []string
		for n, add := range names {
			if add {
				added = append(added, n)
			}
		}
		if len(added) > 0 {
			sort.Strings(added)
			approved = append(approved, added...)
			sort.Strings(approved)
			pnpmCfg["onlyBuiltDependencies"] = approved
			if err := pkg.write(root); err != nil {
				return err
			}
			fmt.Fprintf(out, "approved build scripts: %s\n", strings.Join(added, ", "))
			cmd := exec.Command("pnpm", "install")
			cmd.Dir = root
			cmd.Stdout = out
			cmd.Stderr = errOut
			cmd.Run()
		}
	}

	if opts.verify {
		if s := pkg.scripts(); s != nil && s["build"] != nil {
			fmt.Fprintln(out, "── pnpm run build (verify)")
			cmd := exec.Command("pnpm", "run", "build")
			cmd.Dir = root
			cmd.Stdout = out
			cmd.Stderr = errOut
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("verify build failed: %w", err)
			}
		}
	}
	fmt.Fprintln(out, "Migrated to pnpm.")
	return nil
}

// ── yarn-berry ─────────────────────────────────────────────────────────────

func yarnVersion(root string) (string, error) {
	out, err := exec.Command("yarn", "--version").Output()
	if err != nil {
		return "", fmt.Errorf("yarn not available")
	}
	return strings.TrimSpace(string(out)), nil
}

func yarnBerryAudit(root string) ([]string, error) {
	if !fileExists(filepath.Join(root, "yarn.lock")) {
		return nil, fmt.Errorf("no yarn.lock")
	}
	v, err := yarnVersion(root)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(v, "1.") {
		return []string{"yarn " + v + " → berry"}, nil
	}
	return nil, nil
}

func yarnBerryApply(root string, opts migrateOpts, out, errOut io.Writer) error {
	issues, err := yarnBerryAudit(root)
	if err != nil {
		return err
	}
	if len(issues) == 0 {
		fmt.Fprintln(out, "yarn is already on berry — nothing to do.")
		return nil
	}
	steps := [][]string{
		{"corepack", "enable"},
		{"yarn", "set", "version", "berry"},
		{"yarn", "install"},
	}
	for _, argv := range steps {
		fmt.Fprintf(out, "── %s\n", strings.Join(argv, " "))
		if opts.dryRun {
			continue
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = root
		cmd.Stdout = out
		cmd.Stderr = errOut
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s failed: %w", argv[0], err)
		}
	}
	if opts.dryRun {
		fmt.Fprintln(out, "Dry run — no changes written.")
	} else if v, err := yarnVersion(root); err == nil {
		fmt.Fprintf(out, "Migration complete — now running yarn %s\n", v)
	}
	return nil
}
