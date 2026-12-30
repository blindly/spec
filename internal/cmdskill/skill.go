package cmdskill

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/skills"
	"github.com/blindly/spec/internal/spec"
	skilldata "github.com/blindly/spec/skills"
)

var AgentSkillDirs = skills.AgentSkillDirs

var agentGlobalSkillDirs = skills.AgentGlobalSkillDirs

// devinConfigDirFor resolves Devin's user config directory. Devin follows
// XDG on Linux/macOS and %APPDATA% on Windows.
func devinConfigDirFor(goos, home string, getenv func(string) string) string {
	return skills.DevinConfigDirFor(goos, home, getenv)
}

func devinGlobalSkillDirFor(goos, home string, getenv func(string) string) string {
	return skills.DevinGlobalSkillDirFor(goos, home, getenv)
}

func devinGlobalSkillDir(home string) string { return skills.DevinGlobalSkillDir(home) }

func agentGlobalSkillDir(name, home string) (string, bool) {
	return skills.AgentGlobalSkillDir(name, home)
}

func knownAgentGlobalSkillDir(name string) bool { return skills.KnownAgentGlobalSkillDir(name) }

// agentGlobalSkillDirsFor returns absolute user-level skill dirs for the
// named agents — deduped, skipping names spec doesn't know.
func agentGlobalSkillDirsFor(home string, names ...string) []string {
	return skills.AgentGlobalSkillDirsFor(home, names...)
}

// allAgentGlobalSkillDirs returns every known user-level target, including
// Devin's platform-specific dir, for scanning former targets.
func allAgentGlobalSkillDirs(home string) []string { return skills.AllAgentGlobalSkillDirs(home) }

var defaultSkillTargets = skills.DefaultSkillTargets

func skillLibraryDir() string {
	p := config.GlobalConfigPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "skills")
}

func RepoSkillDir(root, name string) string {
	return filepath.Join(root, repo.ConfigDir, "skills", name)
}

func LibrarySkillDir(name string) string {
	return filepath.Join(skillLibraryDir(), name)
}

func IsDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// agentSkillDirsFor returns the skill dirs each named agent maps to —
// deduped, skipping names spec doesn't know.
func agentSkillDirsFor(m map[string]string, names ...string) []string {
	return skills.AgentSkillDirsFor(m, names...)
}

// MapValues returns m's values, sorted, for deterministic scans.
func MapValues(m map[string]string) []string { return skills.MapValues(m) }

// SkillTargets are additive: the configured agent's own dir plus every
// skill_agents dir, plus any raw dirs in skill_targets. When nothing is
// configured at all, fall back to the standard set.
func SkillTargets(cfg config.Config) []string {
	names := append([]string{cfg.Agent}, cfg.SkillAgents...)
	targets := config.UnionStrings(agentSkillDirsFor(AgentSkillDirs, names...), cfg.SkillTargets)
	if len(targets) == 0 {
		return defaultSkillTargets
	}
	return targets
}

// SkillGlobalTargets mirrors skillTargets one level up: agent dirs under
// the home dir plus raw skill_global_targets entries — all read from the
// global config file (a user-level view, repo overrides don't apply).
func SkillGlobalTargets() []string {
	home, _ := os.UserHomeDir()
	raw := config.ParseConfigFile(config.GlobalConfigPath())
	names := append([]string{strings.Trim(raw["agent"], `"'`)}, config.ParseList(raw["skill_agents"])...)
	targets := agentGlobalSkillDirsFor(home, names...)
	for _, d := range config.ParseList(raw["skill_global_targets"]) {
		if strings.HasPrefix(d, "~/") {
			d = filepath.Join(home, d[2:])
		} else if !filepath.IsAbs(d) {
			d = filepath.Join(home, d)
		}
		targets = append(targets, d)
	}
	if len(targets) == 0 {
		targets = allAgentGlobalSkillDirs(home)
	}
	return targets
}

// managedGlobalSkillNames are operational spec skills distributed globally
// by the binary. They are implicitly enabled at user scope and are not
// installed into repo targets unless a repo deliberately forks one under
// .spec/skills/<name>.
var managedGlobalSkillNames = []string{"spec", "spec-ready", "patterns", "red-team"}

func IsManagedGlobalSkill(name string) bool {
	return contains(managedGlobalSkillNames, name)
}

func managedGlobalSkillSet() map[string]bool {
	return StringSet(managedGlobalSkillNames)
}

// EmbeddedSkillFiles reads the complete embedded payload for one managed
// operational skill, keyed by slash-relative path inside that skill.
func EmbeddedSkillFiles(name string) (map[string][]byte, error) {
	files := map[string][]byte{}
	root := name
	err := fs.WalkDir(skilldata.EmbeddedSkillFS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.FromSlash(p))
		if err != nil {
			return err
		}
		data, err := skilldata.EmbeddedSkillFS.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	return files, err
}

// SkillFiles returns a skill's contents keyed by slash-relative path.
// dir == "" reads the embedded spec skill for legacy callers. A missing dir is
// (nil, nil), not an error.
func SkillFiles(dir string) (map[string][]byte, error) {
	if dir == "" {
		return EmbeddedSkillFiles("spec")
	}
	return skills.Files(dir)
}

func skillFilesEqual(a, b map[string][]byte) bool { return skills.FilesEqual(a, b) }

// WriteSkillFiles replaces dir's contents with files.
func WriteSkillFiles(dir string, files map[string][]byte) error {
	return skills.WriteFiles(dir, files)
}

func writeSkillTree(dir string, files map[string][]byte) error { return skills.WriteTree(dir, files) }

// skillFilePerm is the install mode for one skill file. Python hooks are
// executable so they can be invoked directly as well as through a Python
// interpreter.
func skillFilePerm(rel string) os.FileMode { return skills.FilePerm(rel) }

// repairSkillFilePerms restores generated executable bits without touching
// file contents. It reports whether any mode changed.
func repairSkillFilePerms(dir string, files map[string][]byte) (bool, error) {
	return skills.RepairFilePerms(dir, files)
}

// skillFilePermsCurrent reports whether Python hook files in dir are
// executable. Missing files are content problems handled elsewhere; modes of
// non-hook files are user data, not generated state.
func skillFilePermsCurrent(dir string, files map[string][]byte) bool {
	return skills.FilePermsCurrent(dir, files)
}

// managedSkillLibraryStatus compares one physical managed library copy with
// the binary's embedded update payload.
func managedSkillLibraryStatus(name string) string {
	embedded, _ := EmbeddedSkillFiles(name)
	library, err := SkillFiles(LibrarySkillDir(name))
	switch {
	case err != nil:
		return "unreadable"
	case library == nil:
		return "missing"
	case !skillFilesEqual(library, embedded) || !skillFilePermsCurrent(LibrarySkillDir(name), embedded):
		return "stale"
	default:
		return "current"
	}
}

// SkillFilesForSource resolves the bytes for a source, including embedded
// built-in managed skills whose source has no filesystem directory.
func SkillFilesForSource(src SkillSource) (map[string][]byte, error) {
	if src.Kind == "built-in" {
		return EmbeddedSkillFiles(src.Name)
	}
	return SkillFiles(src.Dir)
}

// skillDescForSource returns the source description without treating every
// embedded built-in as the spec skill payload.
func skillDescForSource(src SkillSource) string {
	if src.Kind == "built-in" {
		files, err := EmbeddedSkillFiles(src.Name)
		if err != nil {
			return ""
		}
		return skills.Description(string(files["SKILL.md"]))
	}
	return skillDesc(src.Dir)
}

// skillLinkTarget returns the symlink target for installing src at dst,
// or false when the kind must be copied (built-in — embedded, no source
// dir). repo skills link relatively when the install target is inside
// the repo (a repo move doesn't break it); targets outside root get an
// absolute link — a ../ chain to an external dir breaks if either side
// moves. library skills link absolutely.
func skillLinkTarget(root, dst string, src SkillSource) (string, bool) {
	return skills.LinkTarget(root, dst, src.Dir, src.Kind)
}

// SkillInstallStatus reports the state at dst for the resolved source:
// "current" (right link, or matching copy for kinds that can't link),
// "missing", "relink" (link to another source), "copied" (real dir
// matching the source — a valid link fallback, upgradeable when linking
// works), or "stale" (differs).
func SkillInstallStatus(root, dst string, src SkillSource, srcFiles map[string][]byte) string {
	return skills.InstallStatus(root, dst, src.Dir, src.Kind, srcFiles)
}

// installSkill materializes the install at dst: a symlink to the source
// dir when the kind links, else a file copy. Link failures (Windows
// privileges, cross-device) fall back to copy. Returns "linked" or
// "copied" — what was actually written.
func installSkill(root, dst string, src SkillSource, srcFiles map[string][]byte) (string, error) {
	return skills.Install(root, dst, src.Dir, src.Kind, srcFiles)
}

func SkillDirNames(dir string) []string { return skills.DirNames(dir) }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

type SkillSource = skills.Source

// ResolveSkill applies the install-time chain: .spec/skills/<name> →
// physical library for managed operational skills → skills: entry → library →
// embedded fallback (managed operational skills only). A name in skills: whose library entry is
// gone resolves to no source (orphaned).
func ResolveSkill(st spec.Store, cfg config.Config, name string) SkillSource {
	return skillResolver(st, cfg).Resolve(name)
}

// ResolveGlobalSkill is the global-scope resolution: user-level installs
// are always sourced from the library (or the embedded bootstrap for spec).
// Repo-owned shadowing is repo-scope only — global sync has no repo
// context, so the library is the canonical source at global scope, and a
// same-named repo-owned skill must not rewrite the expectation.
func ResolveGlobalSkill(name string) SkillSource {
	return skills.Resolver{
		RepoSkillDir: func(string) string { return "" },
		LibraryDir:   LibrarySkillDir,
		Managed:      IsManagedGlobalSkill,
		Enabled:      func(string) bool { return false },
	}.Global(name)
}

// readableSkill resolves for view/edit/refine: .spec/skills → library →
// built-in, ignoring skills: membership (a library skill needn't be
// enabled to be read or refined).
func readableSkill(st spec.Store, name string) SkillSource {
	return skillResolver(st, config.Config{}).Readable(name)
}

// skillResolver wires root layout/policy into the packaged resolution chain.
func skillResolver(st spec.Store, cfg config.Config) skills.Resolver {
	return skills.Resolver{
		RepoSkillDir: func(name string) string { return RepoSkillDir(st.Root, name) },
		LibraryDir:   LibrarySkillDir,
		Managed:      IsManagedGlobalSkill,
		Enabled:      func(name string) bool { return contains(cfg.Skills, name) },
	}
}

// SkillNames resolves every skill name known to the repo: .spec/skills
// entries, skills: entries, and the implicit global operational skills.
func SkillNames(st spec.Store, cfg config.Config) []string {
	set := managedGlobalSkillSet()
	for _, n := range SkillDirNames(filepath.Join(st.Root, repo.ConfigDir, "skills")) {
		set[n] = true
	}
	for _, n := range cfg.Skills {
		set[n] = true
	}
	var names []string
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// repoSkillNames is the repo-scope install set: repo-owned skills and this
// repo's own skills: entries. Managed operational skills and globally-enabled
// library skills are NOT in it — they install to the user-level dirs only;
// harnesses merge the scopes. A deliberate .spec/skills/spec fork is repo-
// owned and therefore still appears through the directory scan.
func repoSkillNames(st spec.Store) []string {
	set := map[string]bool{}
	for _, n := range SkillDirNames(filepath.Join(st.Root, repo.ConfigDir, "skills")) {
		set[n] = true
	}
	for _, n := range config.ConfigFileSkills(config.RepoConfigPath(st.Root)) {
		// Managed operational skills are global even if a legacy or hand-written
		// skills: entry names them. A repo fork appears through the directory
		// scan above, so the config entry never changes repo-scope installation.
		if IsManagedGlobalSkill(n) {
			continue
		}
		set[n] = true
	}
	var names []string
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// SkillUsesGlobalTargets reports whether a repo listing/check should audit
// name in user-level install dirs. Managed operational skills are global
// unless the repo deliberately forks them under .spec/skills/<name>.
func SkillUsesGlobalTargets(st spec.Store, repoSet, globalSet map[string]bool, name string) bool {
	if IsManagedGlobalSkill(name) && !IsDir(RepoSkillDir(st.Root, name)) {
		return true
	}
	if repoSet[name] {
		return false
	}
	return globalSet[name]
}

// bestSkillFiles returns the content a repo-owned copy of name should start
// from: an installed copy that diverges from the resolved source (preserving
// hand edits), else the resolved source itself.
func bestSkillFiles(st spec.Store, cfg config.Config, name string) (map[string][]byte, error) {
	src := ResolveSkill(st, cfg, name)
	if src.Dir == "" && src.Kind == "" {
		// orphaned or unknown: fall back to an installed copy (resolve a
		// leftover link first — WalkDir won't descend a symlinked root)
		for _, t := range SkillTargets(cfg) {
			p := filepath.Join(st.Root, t, name)
			if li, err := os.Lstat(p); err == nil && li.Mode()&os.ModeSymlink != 0 {
				if tg, err := filepath.EvalSymlinks(p); err == nil {
					p = tg
				}
			}
			if files, _ := SkillFiles(p); files != nil {
				return files, nil
			}
		}
		return nil, fmt.Errorf("no skill %q", name)
	}
	srcFiles, err := SkillFilesForSource(src)
	if err != nil {
		return nil, err
	}
	for _, t := range SkillTargets(cfg) {
		dst := filepath.Join(st.Root, t, name)
		if li, err := os.Lstat(dst); err == nil && li.Mode()&os.ModeSymlink != 0 {
			continue // a link can't diverge from its source
		}
		installed, err := SkillFiles(dst)
		if err != nil {
			return nil, err
		}
		if installed != nil && !skillFilesEqual(installed, srcFiles) {
			return installed, nil
		}
	}
	return srcFiles, nil
}

// writeSkillsConfig replaces the skills: list in the config file at path;
// an empty list drops the key.
func writeSkillsConfig(path string, skills []string) error {
	v := ""
	if len(skills) > 0 {
		v = "[" + strings.Join(skills, ", ") + "]"
	}
	return config.SetConfigKeyIn(path, "skills", v)
}

func StringSet(list []string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, s := range list {
		set[s] = true
	}
	return set
}

func withoutSkill(skills []string, name string) []string {
	var out []string
	for _, s := range skills {
		if s != name {
			out = append(out, s)
		}
	}
	return out
}

// skillDesc returns the skill's one-line description from its SKILL.md
// frontmatter; dir == "" reads the embedded fallback.
func skillDesc(dir string) string {
	var data string
	if dir == "" {
		data = skilldata.SpecSkillPayload()
	} else {
		b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			return ""
		}
		data = string(b)
	}
	return skills.Description(data)
}

// lintSkillDir reports how a skill dir falls short of the SKILL.md
// contract: missing file or missing description. name: is display
// metadata and need not match the directory, which remains the identity.
// Notes, never hard failures.
func lintSkillDir(dir string) []string { return skills.LintDir(dir) }

// repoRegistryPath is the advisory list of known spec-managed repos —
// one absolute root per line, under the global config dir.
func repoRegistryPath() string {
	return skills.RegistryPath(config.GlobalConfigPath())
}

// registerRepo records root in the registry; best-effort and idempotent.
// Entries whose repo no longer holds a .spec dir are pruned on write.
func registerRepo(root string) {
	skills.Register(repoRegistryPath(), root, repo.ConfigDir)
}

// RegisteredRepos returns the registry entries that still hold a spec
// dir — stale entries are silently pruned from the result.
func RegisteredRepos() []string {
	return skills.Registered(repoRegistryPath(), repo.ConfigDir)
}

// reposUsingSkill returns registered repo roots whose repo-level
// skills: enables name.
func reposUsingSkill(name string) []string {
	var out []string
	for _, r := range RegisteredRepos() {
		if contains(config.ConfigFileSkills(config.RepoConfigPath(r)), name) {
			out = append(out, r)
		}
	}
	return out
}

// ensureRepoSkill makes .spec/skills/<name> exist: implicit adopt for a
// managed skill (drops the skills: entry), implicit copy for a library-only
// or built-in skill. Returns the repo skill dir.
func ensureRepoSkill(st spec.Store, cfg config.Config, name string) (string, error) {
	dst := RepoSkillDir(st.Root, name)
	if IsDir(dst) {
		return dst, nil
	}
	files, err := bestSkillFiles(st, cfg, name)
	if err != nil {
		return "", err
	}
	if err := WriteSkillFiles(dst, files); err != nil {
		return "", err
	}
	repoSkills := config.ConfigFileSkills(config.RepoConfigPath(st.Root))
	if contains(repoSkills, name) {
		if err := writeSkillsConfig(config.RepoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
			return "", err
		}
	}
	return dst, nil
}

// colWidth returns the longest name's length — the padding width for a
// column so entries with names longer than a fixed gutter stay aligned.
func colWidth(names ...string) int {
	w := 0
	for _, n := range names {
		if len(n) > w {
			w = len(n)
		}
	}
	return w
}

// targetDir resolves a target dir against the repo root — absolute
// targets (the ~/ global dirs) are used as-is.
func targetDir(root, target string) string { return skills.TargetDir(root, target) }

// JoinTarget joins a target dir with a skill name under the root.
func JoinTarget(root, target, name string) string { return skills.JoinTarget(root, target, name) }

// skillStatusLine describes one resolved skill across the target dirs.
// scope is "repo" or "global" for skills: entries — which level enabled them.
// The boolean results report whether the skill is usable and whether any
// actionable target state (relink/stale/missing) was shown. Matching copies
// are valid fallback installs, so they render as current in this summary.
func skillStatusLine(st spec.Store, cfg config.Config, targets []string, name, scope string, width int, globalScope bool) (string, bool, bool) {
	src := ResolveSkill(st, cfg, name)
	if globalScope {
		src = ResolveGlobalSkill(name)
	}
	label := src.Kind
	if src.Kind == "repo" && contains(cfg.Skills, name) {
		label = "repo (shadowed)"
	}
	if src.Kind == "library" && scope != "" {
		label = "library(" + scope + ")"
	}
	if src.Kind == "" {
		label = "orphaned"
	}
	ok := src.Kind != ""
	var srcFiles map[string][]byte
	if src.Kind != "" {
		srcFiles, _ = SkillFilesForSource(src)
	}
	// One status: "current" when every target matches the source, including
	// exact copy fallbacks — otherwise only actionable targets are named
	// (target:status). Orphans name where the leftover install still sits.
	var status string
	targetProblems := false
	if src.Kind == "" {
		ok = false
		var present []string
		for _, t := range targets {
			if _, err := os.Lstat(JoinTarget(st.Root, t, name)); err == nil {
				present = append(present, t)
			}
		}
		status = "orphaned"
		if len(present) > 0 {
			status += " in " + strings.Join(present, ", ")
		}
	} else {
		var states []string
		for _, t := range targets {
			dst := JoinTarget(st.Root, t, name)
			if s := SkillInstallStatus(st.Root, dst, src, srcFiles); s != "current" && s != "copied" {
				states = append(states, t+":"+s)
				ok = false
				targetProblems = true
			}
		}
		status = "current"
		if len(states) > 0 {
			status = strings.Join(states, "  ")
		}
	}
	line := fmt.Sprintf("%-*s %-16s %s", width, name, label, status)
	if src.Kind != "" {
		if desc := skillDescForSource(src); desc != "" {
			line += "  " + desc
		}
	}
	return line, ok, targetProblems
}

// checkSkillInstalls audits the resolved skill set's installs for
// spec check: a stale or missing install means the harness reads
// outdated (or no) skill guidance. Returns the problem count;
// equal-content copies are valid link-fallback installs.
func checkSkillInstalls(st spec.Store, out io.Writer) int {
	return CheckSkillInstallsScoped(st, out, repo.CheckAll)
}

func CheckSkillInstallsScoped(st spec.Store, out io.Writer, scope repo.CheckScope) int {
	problems := 0
	if scope != repo.CheckRepo {
		n, err := reconcileGlobalSkills(out, false, true, "", os.Symlink)
		problems += n
		if err != nil {
			fmt.Fprintf(out, "FAIL  %v\n", err)
			problems++
		}
	}
	if scope == repo.CheckGlobal {
		return problems
	}
	cfg := config.LoadConfig(st.Root)
	targets := SkillTargets(cfg)
	for _, n := range unknownSkillAgents(cfg) {
		fmt.Fprintf(out, "WARN  skill_agents entry %q has no known skill dir\n", n)
	}
	for _, name := range repoSkillNames(st) {
		src := ResolveSkill(st, cfg, name)
		if src.Kind == "" {
			problems++
			fmt.Fprintf(out, "FAIL  skill %s in skills: has no resolvable source\n", name)
			continue
		}
		srcFiles, _ := SkillFilesForSource(src)
		if src.Dir != "" {
			for _, p := range lintSkillDir(src.Dir) {
				fmt.Fprintf(out, "WARN  %s: %s\n", src.Dir, p)
			}
		}
		const verb = "spec sync"
		for _, t := range targets {
			dst := JoinTarget(st.Root, t, name)
			switch status := SkillInstallStatus(st.Root, dst, src, srcFiles); status {
			case "current", "copied":
			case "stale":
				problems++
				fix := verb + " --force"
				if src.Kind == "built-in" {
					fix = verb
				}
				fmt.Fprintf(out, "FAIL  %s stale (differs from source; inspect: spec skill diff %s; overwrite: %s)\n", dst, name, fix)
			default:
				problems++
				fmt.Fprintf(out, "FAIL  %s %s — run '%s'\n", dst, status, verb)
			}
		}
	}
	return problems
}

// SyncSkills materializes the resolved skill set into each target dir.
// force overwrites installed copies that differ from their source; without
// it they are reported stale and left alone. hooks=false skips the resolved
// git-hook set — used by side-effect syncs that must not write into
// .git/hooks. Returns the number of non-current paths.
func SyncSkills(st spec.Store, cfg config.Config, targets []string, force, quiet, hooks bool, out io.Writer) (int, error) {
	if err := cfg.ListError(); err != nil {
		return 0, err
	}
	// generated skill dirs are install output — ensure .gitignore covers
	// them (and secrets facts) on every repo sync, not only at spec init;
	// repo-free library commands skip this (no .gitignore context).
	// Same for the agent-pointer files harnesses read at session start.
	if IsDir(filepath.Join(st.Root, repo.ConfigDir)) {
		registerRepo(st.Root)
		if err := repo.EnsureGitignore(st.Root, targets); err != nil {
			return 0, err
		}
		pointerOut := out
		if quiet {
			pointerOut = io.Discard
		}
		if err := repo.EnsureAgentPointers(st.Root, pointerOut); err != nil {
			return 0, err
		}
		if hooks {
			ensureSpecHooks(st.Root, out)
		}
	}
	bad := 0
	guard := newRepoSkillGuard()
	resolved := map[string]bool{}
	for _, name := range repoSkillNames(st) {
		src := ResolveSkill(st, cfg, name)
		resolved[name] = true
		if src.Kind == "" {
			bad++
			fmt.Fprintf(out, "%-8s %s (in skills: but no library entry)\n", "orphaned", name)
			continue
		}
		if src.Kind != "repo" {
			if err := guard.libraryAccess(name); err != nil {
				bad++
				fmt.Fprintln(out, "SKIP", err)
				continue
			}
		}
		srcFiles, err := SkillFilesForSource(src)
		if err != nil {
			return bad, err
		}
		for _, t := range targets {
			dst := JoinTarget(st.Root, t, name)
			if err := guard.destinationAccess(dst); err != nil {
				bad++
				fmt.Fprintln(out, "SKIP", err)
				continue
			}
			status := SkillInstallStatus(st.Root, dst, src, srcFiles)
			if guard.loadErr != nil && status != "current" && status != "missing" {
				// With an opaque inventory, a former custom global target may
				// now look repo-scoped. Only replace an independently known
				// repo install in this case.
				source, _ := filepath.Abs(src.Dir)
				if !possibleLegacyInstall(dst, source, embeddedSkillDigest(srcFiles)) {
					bad++
					fmt.Fprintf(out, "SKIP  %s (cannot establish repository ownership: %v)\n", dst, guard.loadErr)
					continue
				}
			}
			switch {
			case status == "current":
			case status == "stale" && !force:
				bad++
				fmt.Fprintf(out, "%-8s %s (differs from source; inspect: spec skill diff %s; overwrite: spec sync --force)\n", "stale", dst, name)
				continue
			default:
				what, err := installSkill(st.Root, dst, src, srcFiles)
				if err != nil {
					return bad, err
				}
				status = what
			}
			if !quiet {
				fmt.Fprintf(out, "%-8s %s\n", status, dst)
			}
		}
	}
	return bad, pruneRepoSkillTargets(st, guard, targets, resolved, quiet, out)
}

// Repository pruning is independent of the global inventory and requires
// evidence tied to this repo or the same-named library entry. A reserved
// operational name alone does not establish ownership of an old install.
func pruneRepoSkillTargets(st spec.Store, guard repoSkillGuard, targets []string, resolved map[string]bool, quiet bool, out io.Writer) error {
	inTarget := StringSet(targets)
	for _, t := range config.UnionStrings(targets, MapValues(AgentSkillDirs)) {
		tdir := targetDir(st.Root, t)
		entries, _ := os.ReadDir(tdir)
		for _, e := range entries {
			name := e.Name()
			if !(e.IsDir() || e.Type()&os.ModeSymlink != 0) || (resolved[name] && inTarget[t]) {
				continue
			}
			dst := filepath.Join(tdir, name)
			if err := guard.destinationAccess(dst); err != nil {
				fmt.Fprintln(out, "SKIP", err)
				continue
			}
			removable, err := repoLegacySkillInstall(st, guard, dst, name)
			if err != nil {
				fmt.Fprintf(out, "SKIP  %s (%v)\n", dst, err)
				continue
			}
			if !removable {
				if !quiet || IsManagedGlobalSkill(name) {
					fmt.Fprintf(out, "%-8s %s (ownership not established; leaving untouched)\n", "local", dst)
				}
				continue
			}
			if err := os.RemoveAll(dst); err != nil {
				return err
			}
			fmt.Fprintln(out, "removed", dst)
		}
	}
	return nil
}

func runRepoSync(st spec.Store, cfg config.Config, targets []string, force, quiet, hooks bool, out io.Writer) error {
	bad, err := SyncSkills(st, cfg, targets, force, quiet, hooks, out)
	if err != nil {
		return err
	}
	ReportDormantSkillGates(st, cfg, out)
	if bad > 0 {
		return fmt.Errorf("%d skill path(s) not synced", bad)
	}
	ReportTrackedGeneratedSkills(st.Root, targets, out)
	return nil
}

// CmdSync is the canonical generated-integration sync: repo skills,
// generated pointers/ignore entries, and the resolved git hooks by default;
// user-level skill state with --global. `spec skill sync` remains the
// compatibility spelling and deliberately uses the same implementation.
func CmdSync(out, errOut io.Writer, args []string) error {
	global := false
	allRepos := false
	force := false
	quiet := false
	hooks := true
	for _, a := range args {
		switch a {
		case "--global":
			global = true
		case "--all-repos":
			allRepos = true
		case "--force":
			force = true
		case "--quiet":
			quiet = true
		case "--no-hooks":
			hooks = false
		default:
			return fmt.Errorf("usage: spec sync [--global|--all-repos] [--force] [--quiet] [--no-hooks]")
		}
	}
	if global && allRepos {
		return fmt.Errorf("--global and --all-repos are mutually exclusive")
	}
	if allRepos {
		return syncRegisteredRepos(out, errOut, force, quiet, hooks)
	}
	if global {
		return CmdSkillGlobal(out, errOut, "sync", "", force, quiet)
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	return runRepoSync(st, cfg, SkillTargets(cfg), force, quiet, hooks, out)
}

func syncRegisteredRepos(out, errOut io.Writer, force, quiet, hooks bool) error {
	roots := RegisteredRepos()
	failed := 0
	for _, root := range roots {
		if !quiet {
			fmt.Fprintln(out, "Syncing", root)
		}
		cfg := config.LoadConfig(root)
		if err := runRepoSync(spec.Store{Root: root}, cfg, SkillTargets(cfg), force, quiet, hooks, out); err != nil {
			failed++
			fmt.Fprintf(errOut, "%s: %v\n", root, err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d registered repositories failed to sync", failed, len(roots))
	}
	if !quiet {
		fmt.Fprintf(out, "Synced %d registered repositories\n", len(roots))
	}
	return nil
}

func CmdSkill(out, errOut io.Writer, args []string) error {
	var sub, operand, operand2 string
	var global, force, library, local, noEdit, quiet bool
	var positional []string
	for _, a := range args {
		switch a {
		case "--global":
			global = true
		case "--force":
			force = true
		case "--library":
			library = true
		case "--local":
			local = true
		case "--no-edit":
			noEdit = true
		case "--quiet":
			quiet = true
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) > 0 {
		sub = positional[0]
	}
	if len(positional) > 1 {
		operand = positional[1]
	}
	if len(positional) > 2 {
		if sub != "import" || len(positional) > 3 {
			return fmt.Errorf("usage: spec skill [library|check|sync|update|view|which|diff|new|edit|refine|use|unuse|adopt|push|import|rm <name>] [--global|--force|--library|--local]")
		}
		operand2 = positional[2]
		if !repo.PersonaNamePattern.MatchString(operand2) {
			return fmt.Errorf("invalid skill name %q", operand2)
		}
	}

	if global {
		return CmdSkillGlobal(out, errOut, sub, operand, force, quiet)
	}

	st, err := repo.MustStore()
	if err != nil {
		// library-level commands never touch repo state — run them
		// outside a spec-managed repo
		if sub == "" || sub == "library" {
			cfg := config.LoadConfig("")
			if err := cfg.ListError(); err != nil {
				return err
			}
			return cmdSkillLibraryList(spec.Store{}, cfg, out)
		}
		repoFree := library && (sub == "import" || sub == "new") ||
			(sub == "edit" || sub == "refine") && !local ||
			sub == "view"
		if !repoFree {
			return err
		}
		st = spec.Store{Root: "."}
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	targets := SkillTargets(cfg)

	switch sub {
	case "library":
		return cmdSkillLibraryList(st, cfg, out)
	case "", "check":
		bad := 0
		repoSet := StringSet(config.ConfigFileSkills(config.RepoConfigPath(st.Root)))
		globalSet := StringSet(config.ConfigFileSkills(config.GlobalConfigPath()))
		names := SkillNames(st, cfg)
		avail := AvailableSkills(st, cfg)
		w := colWidth(append(append([]string{}, names...), avail...)...)
		fmt.Fprintln(out, "enabled")
		showInstallLegend := false
		for _, name := range names {
			scope := ""
			globalScope := SkillUsesGlobalTargets(st, repoSet, globalSet, name)
			switch {
			case globalScope && IsManagedGlobalSkill(name):
				scope = "global"
			case repoSet[name]:
				scope = "repo"
			case globalScope:
				scope = "global"
			}
			// global-scope skills install to the user dirs — their
			// status is about those, not the repo's targets
			rowTargets := targets
			if globalScope {
				rowTargets = SkillGlobalTargets()
			}
			line, ok, targetProblems := skillStatusLine(st, cfg, rowTargets, name, scope, w, globalScope)
			fmt.Fprintln(out, "  "+line)
			if !ok {
				bad++
			}
			if targetProblems {
				showInstallLegend = true
			}
		}
		for _, n := range unknownSkillAgents(cfg) {
			fmt.Fprintf(errOut, "note: skill_agents entry %q has no known skill dir — remove it or add a dir via skill_targets\n", n)
		}
		// local skills: dirs in the targets (or any dir a known agent
		// could have used before config changed) that spec didn't
		// install and doesn't manage — listed, never removed
		scan := config.UnionStrings(targets, MapValues(AgentSkillDirs))
		locals := localSkillDirs(st, scan, StringSet(names))
		if len(locals) > 0 {
			fmt.Fprintln(out, "\nlocal (installed by other means — spec doesn't manage; 'spec skill import' adopts)")
			for _, n := range sortedKeys(locals) {
				fmt.Fprintf(out, "  %-*s %s\n", w, n, strings.Join(locals[n], ", "))
			}
		}
		if len(avail) > 0 {
			fmt.Fprintf(out, "\n%d more in the library — 'spec skill library'\n", len(avail))
		}
		if showInstallLegend {
			fmt.Fprintln(out, "\ninstall state vs source — relink: wrong source · stale: differs · missing: absent — 'spec sync' repairs")
		}
		linted := map[string]bool{}
		for _, name := range names {
			if src := ResolveSkill(st, cfg, name); src.Dir != "" && !linted[src.Dir] {
				linted[src.Dir] = true
				for _, p := range lintSkillDir(src.Dir) {
					fmt.Fprintf(errOut, "note: skill %s: %s\n", src.Dir, p)
				}
			}
		}
		for _, n := range SkillDirNames(skillLibraryDir()) {
			if d := LibrarySkillDir(n); !linted[d] {
				for _, p := range lintSkillDir(d) {
					fmt.Fprintf(errOut, "note: skill %s: %s\n", d, p)
				}
			}
		}
		// Tracked generated installs (FEAT-101): install output under a skill
		// target should not be committed. Advisory, matching spec check.
		ReportTrackedGeneratedSkills(st.Root, targets, out)
		if sub == "check" {
			n, err := reconcileGlobalSkills(out, false, true, "", os.Symlink)
			if err != nil {
				return err
			}
			bad += n
		}
		if sub == "" {
			return nil
		}
		if bad > 0 {
			return fmt.Errorf("%d skill(s) not current; see findings above", bad)
		}
		return nil
	case "sync", "update":
		return runRepoSync(st, cfg, targets, force || sub == "update", quiet, true, out)
	}

	if operand == "" {
		if sub == "import" && !library {
			return cmdSkillImportAll(st, cfg, targets, out, errOut)
		}
		return fmt.Errorf("usage: spec skill %s <name>", sub)
	}
	if sub != "import" && !repo.PersonaNamePattern.MatchString(operand) {
		return fmt.Errorf("usage: spec skill %s <name>", sub)
	}
	name := operand

	switch sub {
	case "which":
		return cmdSkillWhich(st, cfg, name, out)
	case "diff":
		diffTargets := targets
		repoSet := StringSet(config.ConfigFileSkills(config.RepoConfigPath(st.Root)))
		globalSet := StringSet(config.ConfigFileSkills(config.GlobalConfigPath()))
		globalScope := SkillUsesGlobalTargets(st, repoSet, globalSet, name)
		if globalScope {
			diffTargets = SkillGlobalTargets()
		}
		return cmdSkillDiff(st, cfg, diffTargets, name, library, globalScope, out)
	case "view":
		src := readableSkill(st, name)
		if src.Kind == "" {
			return fmt.Errorf("no skill %q", name)
		}
		data, err := os.ReadFile(filepath.Join(src.Dir, "SKILL.md"))
		if src.Kind == "built-in" {
			files, filesErr := EmbeddedSkillFiles(src.Name)
			if filesErr == nil {
				data = files["SKILL.md"]
			}
		} else if err != nil {
			return fmt.Errorf("skill %q has no SKILL.md", name)
		}
		if _, err := out.Write(data); err != nil {
			return err
		}
		fmt.Fprintf(errOut, "(from %s skill)\n", src.Kind)
		return nil
	case "new":
		return cmdSkillNew(st, cfg, name, library, noEdit, out, errOut)
	case "edit":
		return cmdSkillEdit(st, cfg, name, library, local, out, errOut)
	case "refine":
		return cmdSkillRefine(st, cfg, name, local, out, errOut)
	case "use":
		return cmdSkillUse(st, cfg, targets, name, out, errOut)
	case "unuse":
		return cmdSkillUnuse(st, cfg, targets, name, force, out, errOut)
	case "adopt":
		return cmdSkillAdopt(st, cfg, targets, name, out, errOut)
	case "rm":
		return cmdSkillRm(st, cfg, targets, name, library, force, out, errOut)
	case "push":
		return cmdSkillPush(st, name, force, out, errOut)
	case "import":
		return cmdSkillImport(st, cfg, targets, name, operand2, library, out, errOut)
	}
	return fmt.Errorf("usage: spec skill [check|sync|update|view|which|diff|new|edit|refine|use|unuse|adopt|push|import|rm <name>] [--global|--force|--library|--local]")
}

// cmdSkillWhich prints a name's install-time resolution: the source
// kind and directory, "orphaned" for a skills: entry with no source,
// "not enabled" for a readable skill outside the resolved set.
func cmdSkillWhich(st spec.Store, cfg config.Config, name string, out io.Writer) error {
	src := ResolveSkill(st, cfg, name)
	if src.Kind != "" {
		dir := src.Dir
		if dir == "" {
			dir = "(embedded)"
		}
		fmt.Fprintf(out, "%s: %s %s\n", name, src.Kind, dir)
		reportSkillUsers(st, name, out)
		return nil
	}
	if contains(cfg.Skills, name) {
		fmt.Fprintf(out, "%s: orphaned (in skills: but no library entry)\n", name)
		reportSkillUsers(st, name, out)
		return nil
	}
	if r := readableSkill(st, name); r.Kind != "" {
		fmt.Fprintf(out, "%s: %s (not enabled) %s\n", name, r.Kind, r.Dir)
		reportSkillUsers(st, name, out)
		return nil
	}
	return fmt.Errorf("no skill %q", name)
}

// reportSkillUsers appends the "enabled in:" line to `which` output:
// this repo's skills:, the global skills:, and registered repos.
func reportSkillUsers(st spec.Store, name string, out io.Writer) {
	var users []string
	cur, _ := filepath.Abs(st.Root)
	if contains(config.ConfigFileSkills(config.RepoConfigPath(st.Root)), name) {
		users = append(users, "this repo")
	}
	if contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
		users = append(users, "global skills:")
	}
	for _, r := range reposUsingSkill(name) {
		if r != cur {
			users = append(users, r)
		}
	}
	if len(users) > 0 {
		fmt.Fprintf(out, "  enabled in: %s\n", strings.Join(users, ", "))
	}
}

// localSkillDirs scans the target dirs for installs not in the resolved
// set — local skills spec didn't install and doesn't manage. Returns
// name → the target dirs holding it.
func localSkillDirs(st spec.Store, targets []string, resolved map[string]bool) map[string][]string {
	out := map[string][]string{}
	guard := newRepoSkillGuard()
	for _, t := range targets {
		tdir := targetDir(st.Root, t)
		entries, _ := os.ReadDir(tdir)
		for _, e := range entries {
			if !(e.IsDir() || e.Type()&os.ModeSymlink != 0) || resolved[e.Name()] {
				continue
			}
			dst := filepath.Join(tdir, e.Name())
			if guard.destinationAccess(dst) != nil {
				continue
			}
			if removable, _ := repoLegacySkillInstall(st, guard, dst, e.Name()); removable {
				continue // stranded generated install, not local
			}
			out[e.Name()] = append(out[e.Name()], t)
		}
	}
	return out
}

// unknownSkillAgents returns skill_agents entries that map to no known
// skill dir in either map — a warning, not an error.
func unknownSkillAgents(cfg config.Config) []string {
	var out []string
	for _, n := range cfg.SkillAgents {
		if _, ok := AgentSkillDirs[n]; !ok {
			if !knownAgentGlobalSkillDir(n) {
				out = append(out, n)
			}
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// cmdSkillLibraryList is the `spec skill library` view: every vault
// entry with its enablement scope. Works outside a repo — repo scope
// just shows empty there.
func cmdSkillLibraryList(st spec.Store, cfg config.Config, out io.Writer) error {
	repoSet := StringSet(config.ConfigFileSkills(config.RepoConfigPath(st.Root)))
	globalSet := StringSet(config.ConfigFileSkills(config.GlobalConfigPath()))
	names := SkillDirNames(LibrarySkillDir(""))
	w := colWidth(append(append([]string{}, managedGlobalSkillNames...), names...)...)
	for _, managed := range managedGlobalSkillNames {
		desc := skillDesc(LibrarySkillDir(managed))
		if desc == "" {
			desc = skillDescForSource(SkillSource{Kind: "built-in", Name: managed})
		}
		fmt.Fprintf(out, "%-*s %-16s %s\n", w, managed, "enabled (global)", desc)
	}
	for _, n := range names {
		if IsManagedGlobalSkill(n) {
			continue
		}
		label := "not enabled"
		switch {
		case repoSet[n]:
			label = "enabled (repo)"
		case globalSet[n]:
			label = "enabled (global)"
		}
		fmt.Fprintf(out, "%-*s %-16s %s\n", w, n, label, skillDesc(LibrarySkillDir(n)))
	}
	fmt.Fprintln(out, "\nenable: 'spec skill use <name>' in a repo, 'spec skill use <name> --global' everywhere")
	return nil
}

// AvailableSkills lists library skills not enabled or present in the repo.
func AvailableSkills(st spec.Store, cfg config.Config) []string {
	known := map[string]bool{}
	for _, n := range SkillNames(st, cfg) {
		known[n] = true
	}
	var out []string
	for _, n := range SkillDirNames(skillLibraryDir()) {
		if !known[n] {
			out = append(out, n)
		}
	}
	return out
}

const skillScaffold = `---
name: %s
description: 
---

# %s
`

func cmdSkillNew(st spec.Store, cfg config.Config, name string, library, noEdit bool, out, errOut io.Writer) error {
	dir := RepoSkillDir(st.Root, name)
	if library {
		dir = LibrarySkillDir(name)
	}
	if IsDir(dir) {
		return fmt.Errorf("skill %q already exists at %s", name, dir)
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := spec.WriteFileAtomic(path, []byte(fmt.Sprintf(skillScaffold, name, name)), 0o644); err != nil {
		return err
	}
	if noEdit || !cli.StdinIsTerminal() {
		fmt.Fprintf(out, "Created %s\n", path)
	} else {
		fmt.Fprintf(out, "Opening %s with %s\n", path, cfg.EditorCommand())
		cmd := exec.Command(cfg.EditorCommand(), path)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	if library {
		return nil
	}
	_, err := SyncSkills(st, cfg, SkillTargets(cfg), false, true, true, errOut)
	return err
}

func cmdSkillEdit(st spec.Store, cfg config.Config, name string, library, local bool, out, errOut io.Writer) error {
	var dir string
	switch {
	case library:
		dir = LibrarySkillDir(name)
		if !IsDir(dir) {
			return fmt.Errorf("no library skill %q", name)
		}
	case local:
		var err error
		if dir, err = ensureRepoSkill(st, cfg, name); err != nil {
			return err
		}
	default:
		src := readableSkill(st, name)
		if src.Kind == "" {
			return fmt.Errorf("no skill %q", name)
		}
		if src.Kind == "built-in" {
			return fmt.Errorf("skill %q is built in — use spec skill edit %s --local to fork it", name, name)
		}
		dir = src.Dir
	}
	path := filepath.Join(dir, "SKILL.md")
	fmt.Fprintf(out, "Opening %s with %s\n", path, cfg.EditorCommand())
	cmd := exec.Command(cfg.EditorCommand(), path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if filepath.Dir(dir) != filepath.Join(st.Root, repo.ConfigDir, "skills") {
		return nil // library file — nothing installed to refresh
	}
	_, err := SyncSkills(st, cfg, SkillTargets(cfg), false, true, true, errOut)
	return err
}

func cmdSkillRefine(st spec.Store, cfg config.Config, name string, local bool, out, errOut io.Writer) error {
	ag, err := agent.ResolveFor(cfg, config.DesignAgent)
	if err != nil {
		return err
	}
	if ag == nil {
		return fmt.Errorf("skill refine requires an LLM agent (none configured; set agent/agent_cmd in .spec/config.yml)")
	}
	src := readableSkill(st, name)
	if local {
		dir, err := ensureRepoSkill(st, cfg, name)
		if err != nil {
			return err
		}
		src = SkillSource{Dir: dir, Kind: "repo", Name: name}
	} else if src.Kind == "" {
		return fmt.Errorf("no skill %q", name)
	}
	files, err := SkillFilesForSource(src)
	if err != nil {
		return err
	}
	current := string(files["SKILL.md"])
	var prompt string
	if src.Kind == "repo" {
		prompt = fmt.Sprintf(`You are improving an agent skill file (SKILL.md) named %q for this repository. The file tells the agent how to perform a task or follow a convention here.

Improve the skill below, or draft one when it is empty. Keep it focused on this repository's conventions.

Your reply is written verbatim to the file, so output ONLY the file contents: a SKILL.md document starting with a YAML frontmatter block (--- ... ---) containing name: and description: fields, then a "# " heading. No commentary, no narration, no surrounding code fences.

Current skill:
%s

%s`, name, current, repo.RepoContext(st, 50))
	} else {
		// repo-blind: a shared skill must not absorb repo specifics
		prompt = fmt.Sprintf(`You are improving a reusable agent skill file (SKILL.md) named %q, shared across repositories. The file tells the agent how to perform a task or follow a convention.

Improve the skill below, or draft one when it is empty. It must stay repository-agnostic — no project names, paths, or repo-specific conventions.

Your reply is written verbatim to the file, so output ONLY the file contents: a SKILL.md document starting with a YAML frontmatter block (--- ... ---) containing name: and description: fields, then a "# " heading. No commentary, no narration, no surrounding code fences.

Current skill:
%s`, name, current)
	}
	fmt.Fprintf(out, "Refining skill %q via %s…\n", name, ag.Name)
	output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
	if err != nil {
		return err
	}
	body := agent.SkillDoc(output)
	if meta, _ := spec.ParseFrontmatter(body); spec.MetaGet(meta, "name", "") == "" || spec.MetaGet(meta, "description", "") == "" {
		agent.DumpOutput(errOut, output)
		return fmt.Errorf("agent returned no valid SKILL.md — skill left unchanged")
	}
	var path string
	if src.Kind == "repo" {
		path = filepath.Join(src.Dir, "SKILL.md")
	} else {
		path = filepath.Join(LibrarySkillDir(name), "SKILL.md")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := spec.WriteFileAtomic(path, []byte(body+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "Refined", path, "via", ag.Name)
	if src.Kind == "repo" {
		_, err := SyncSkills(st, cfg, SkillTargets(cfg), false, true, true, errOut)
		return err
	}
	return nil
}

func cmdSkillUse(st spec.Store, cfg config.Config, targets []string, name string, out, errOut io.Writer) error {
	if IsManagedGlobalSkill(name) {
		return fmt.Errorf("the %s skill is managed globally and always enabled", name)
	}
	repoSkills := config.ConfigFileSkills(config.RepoConfigPath(st.Root))
	if contains(repoSkills, name) {
		fmt.Fprintf(out, "Skill %q already enabled\n", name)
		return nil
	}
	if contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
		fmt.Fprintf(out, "Skill %q already enabled via global skills:\n", name)
		return nil
	}
	if !IsDir(LibrarySkillDir(name)) {
		return fmt.Errorf("no library skill %q (see: spec skill)", name)
	}
	repoSkills = append(repoSkills, name)
	if err := writeSkillsConfig(config.RepoConfigPath(st.Root), repoSkills); err != nil {
		return err
	}
	fmt.Fprintf(out, "Using library skill %q\n", name)
	if IsDir(RepoSkillDir(st.Root, name)) {
		fmt.Fprintln(errOut, "note: .spec/skills/"+name+" exists and takes precedence")
	}
	cfg.Skills = config.UnionStrings(cfg.Skills, []string{name})
	_, err := SyncSkills(st, cfg, targets, false, true, true, errOut)
	return err
}

func cmdSkillUnuse(st spec.Store, cfg config.Config, targets []string, name string, force bool, out, errOut io.Writer) error {
	if IsManagedGlobalSkill(name) {
		return fmt.Errorf("the %s skill is managed globally and always enabled", name)
	}
	repoSkills := config.ConfigFileSkills(config.RepoConfigPath(st.Root))
	if !contains(repoSkills, name) {
		if contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
			return fmt.Errorf("skill %q is enabled via global skills: — use spec skill unuse %s --global", name, name)
		}
		return fmt.Errorf("skill %q is not in skills:", name)
	}
	if contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
		// still enabled globally — the repo entry is redundant; drop it
		if err := writeSkillsConfig(config.RepoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
			return err
		}
		fmt.Fprintf(out, "Skill %q removed from repo skills: — still enabled via global skills:\n", name)
		return nil
	}
	src := ResolveSkill(st, cfg, name)
	if src.Kind == "repo" {
		// Detach the library selection, not the repository-owned override.
		if err := writeSkillsConfig(config.RepoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
			return err
		}
		fmt.Fprintf(out, "Skill %q removed from repo skills: — repo override remains installed\n", name)
		return nil
	}
	guard := newRepoSkillGuard()
	if err := guard.libraryAccess(name); err != nil {
		return err
	}
	var remove []string
	source, _ := filepath.Abs(LibrarySkillDir(name))
	_, digest, _ := inspectSkillTree(source, false)
	for _, t := range targets {
		dst := JoinTarget(st.Root, t, name)
		if err := guard.destinationAccess(dst); err != nil {
			return err
		}
		li, err := os.Lstat(dst)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !possibleLegacyInstall(dst, source, digest) && !(li.IsDir() && force) {
			return fmt.Errorf("install at %s has ambiguous ownership — inspect it before detaching", dst)
		}
		remove = append(remove, dst)
	}
	for _, dst := range remove {
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
	}
	if err := writeSkillsConfig(config.RepoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
		return err
	}
	fmt.Fprintf(out, "Skill %q no longer managed\n", name)
	return nil
}

// cmdSkillRm removes a repo-owned skill and its generated installs.
// Installed copies are only removed while they still match the source —
// a differing copy is a fork and needs --force. --library removes the
// library entry instead (enabled repos then report it orphaned).
func cmdSkillRm(st spec.Store, cfg config.Config, targets []string, name string, library, force bool, out, errOut io.Writer) error {
	if library {
		lib := LibrarySkillDir(name)
		if !IsDir(lib) {
			return fmt.Errorf("no library skill %q", name)
		}
		if contains(config.ConfigFileSkills(config.RepoConfigPath(st.Root)), name) {
			fmt.Fprintf(errOut, "note: %s is enabled here — this repo will report it orphaned\n", name)
		}
		if contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
			fmt.Fprintf(errOut, "note: %s is in global skills: — every repo will report it orphaned\n", name)
		}
		cur, _ := filepath.Abs(st.Root)
		var others []string
		for _, r := range reposUsingSkill(name) {
			if r != cur {
				others = append(others, r)
			}
		}
		if len(others) > 0 {
			fmt.Fprintf(errOut, "note: %s is enabled in registered repo(s): %s — they will report it orphaned\n",
				name, strings.Join(others, ", "))
		}
		if err := os.RemoveAll(lib); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed library skill %q\n", name)
		return nil
	}
	dir := RepoSkillDir(st.Root, name)
	if !IsDir(dir) {
		if contains(cfg.Skills, name) {
			return fmt.Errorf("skill %q is managed — use spec skill unuse %s", name, name)
		}
		return fmt.Errorf("no repo skill %q (see: spec skill)", name)
	}
	srcFiles, _ := SkillFiles(dir)
	for _, t := range targets {
		dst := filepath.Join(st.Root, t, name)
		li, err := os.Lstat(dst)
		if err != nil || li.Mode()&os.ModeSymlink != 0 {
			continue // absent, or a generated link — removal only unlinks it
		}
		installed, _ := SkillFiles(dst)
		if installed != nil && !force && !skillFilesEqual(installed, srcFiles) {
			return fmt.Errorf("installed copy at %s differs — --force to remove it anyway", dst)
		}
	}
	for _, t := range targets {
		if err := os.RemoveAll(filepath.Join(st.Root, t, name)); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if IsManagedGlobalSkill(name) {
		fmt.Fprintf(errOut, "note: %s reverts to the managed global skill\n", name)
	}
	fmt.Fprintf(out, "Removed skill %q\n", name)
	return nil
}

func cmdSkillAdopt(st spec.Store, cfg config.Config, targets []string, name string, out, errOut io.Writer) error {
	if IsDir(RepoSkillDir(st.Root, name)) {
		return fmt.Errorf(".spec/skills/%s already exists — it is already repo-owned", name)
	}
	files, err := bestSkillFiles(st, cfg, name)
	if err != nil {
		return fmt.Errorf("skill %q is not managed (nothing to adopt)", name)
	}
	if !contains(cfg.Skills, name) && !IsManagedGlobalSkill(name) && !IsDir(LibrarySkillDir(name)) {
		return fmt.Errorf("skill %q is not managed (nothing to adopt)", name)
	}
	if err := WriteSkillFiles(RepoSkillDir(st.Root, name), files); err != nil {
		return err
	}
	repoSkills := config.ConfigFileSkills(config.RepoConfigPath(st.Root))
	if contains(repoSkills, name) {
		if err := writeSkillsConfig(config.RepoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
			return err
		}
	}
	if contains(config.ConfigFileSkills(config.GlobalConfigPath()), name) {
		fmt.Fprintln(errOut, "note: still in global skills: — the repo copy shadows the library one")
	}
	fmt.Fprintf(out, "Adopted skill %q → %s\n", name, RepoSkillDir(st.Root, name))
	_, err = SyncSkills(st, cfg, targets, false, true, true, errOut)
	return err
}

func cmdSkillPush(st spec.Store, name string, force bool, out, errOut io.Writer) error {
	repoDir := RepoSkillDir(st.Root, name)
	if !IsDir(repoDir) {
		return fmt.Errorf("no repo skill %q (push works on .spec/skills/<name>; adopt a managed skill first)", name)
	}
	repoFiles, err := SkillFiles(repoDir)
	if err != nil {
		return err
	}
	libDir := LibrarySkillDir(name)
	libFiles, err := SkillFiles(libDir)
	if err != nil {
		return err
	}
	var pushed bool
	switch {
	case libFiles == nil:
		if err := WriteSkillFiles(libDir, repoFiles); err != nil {
			return err
		}
		pushed = true
	case skillFilesEqual(libFiles, repoFiles):
		fmt.Fprintf(out, "Skill %q already in sync with the library\n", name)
	case !force:
		return fmt.Errorf("library skill %q differs — --force to overwrite the shared copy", name)
	default:
		if err := WriteSkillFiles(libDir, repoFiles); err != nil {
			return err
		}
		pushed = true
	}
	if pushed {
		fmt.Fprintf(out, "Pushed skill %q → %s\n", name, libDir)
		if n := len(reposUsingSkill(name)); n > 0 {
			fmt.Fprintf(errOut, "note: enabled in %d registered repo(s) — linked installs see the change now, copies need a sync there\n", n)
		}
	}
	return nil
}

// skillImportSources are the directories searched when `import` gets a bare
// skill name rather than a path.
func skillImportSources(st spec.Store, name string) []string {
	home, _ := os.UserHomeDir()
	return []string{
		filepath.Join(st.Root, ".devin", "skills", name),
		filepath.Join(st.Root, ".claude", "skills", name),
		filepath.Join(home, ".claude", "skills", name),
		filepath.Join(devinGlobalSkillDir(home), name),
	}
}

// isGitURL reports whether source looks like a git remote rather than
// a local path or bare skill name.
func isGitURL(source string) bool {
	return strings.Contains(source, "://") ||
		strings.HasPrefix(source, "git@") ||
		strings.HasSuffix(source, ".git")
}

func cmdSkillImport(st spec.Store, cfg config.Config, targets []string, source, sel string, library bool, out, errOut io.Writer) error {
	var srcDir, skillName string
	var extraInRepo []string // other repo dirs holding the same skill
	src := source
	var cloned bool
	if !IsDir(src) && isGitURL(src) {
		tmp, err := os.MkdirTemp("", "spec-skill-import-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		dst := filepath.Join(tmp, "repo")
		fmt.Fprintf(out, "Cloning %s…\n", src)
		cmd := exec.Command("git", "clone", "--depth", "1", "-q", src, dst)
		cmd.Stdout, cmd.Stderr = errOut, errOut
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git clone %s: %w", src, err)
		}
		src, cloned = dst, true
	}
	if IsDir(src) {
		switch repoSkillsDir := filepath.Join(src, repo.ConfigDir, "skills"); {
		case IsDir(repoSkillsDir):
			// a spec-managed repo root — pick one of its repo skills
			names := SkillDirNames(repoSkillsDir)
			switch {
			case sel != "":
				if !contains(names, sel) {
					return fmt.Errorf("no skill %q in %s (has: %s)", sel, repoSkillsDir, strings.Join(names, ", "))
				}
				skillName = sel
			case len(names) == 1:
				skillName = names[0]
			case len(names) == 0:
				return fmt.Errorf("%s has no skills in .spec/skills", src)
			default:
				return fmt.Errorf("%s has several skills (%s) — pass a name", src, strings.Join(names, ", "))
			}
			srcDir = filepath.Join(repoSkillsDir, skillName)
		case cloned:
			return fmt.Errorf("%s has no .spec/skills to import", source)
		default: // a skill dir
			srcDir = src
			if sel != "" {
				skillName = sel
			} else {
				skillName = filepath.Base(filepath.Clean(src))
			}
		}
	} else {
		if sel != "" {
			skillName = sel
		} else {
			skillName = source
		}
		for _, cand := range skillImportSources(st, source) {
			if !IsDir(cand) {
				continue
			}
			if srcDir == "" {
				srcDir = cand
			} else if skills.Contains(st.Root, cand) {
				extraInRepo = append(extraInRepo, cand)
			}
		}
		if srcDir == "" {
			return fmt.Errorf("no skill dir named %q in the usual locations (pass a path or git URL)", source)
		}
	}
	if !repo.PersonaNamePattern.MatchString(skillName) {
		return fmt.Errorf("invalid skill name %q", skillName)
	}
	dst := RepoSkillDir(st.Root, skillName)
	if library {
		dst = LibrarySkillDir(skillName)
	}
	if IsDir(dst) {
		return fmt.Errorf("skill %q already exists at %s", skillName, dst)
	}
	files, err := SkillFiles(srcDir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s contains no files", srcDir)
	}
	if err := WriteSkillFiles(dst, files); err != nil {
		return err
	}
	fmt.Fprintf(out, "Imported %s → %s\n", srcDir, dst)
	if library {
		return nil
	}
	// a source inside the repo is a migration: remove it (git rm when
	// tracked) and let sync regenerate the installed copy from .spec/skills
	for _, d := range append([]string{srcDir}, extraInRepo...) {
		if !skills.Contains(st.Root, d) {
			continue // ~/ copies stay put
		}
		if d != srcDir {
			if other, _ := SkillFiles(d); !skillFilesEqual(files, other) {
				fmt.Fprintf(errOut, "note: %s differs — left in place\n", d)
				continue
			}
		}
		if err := removeSkillSource(st.Root, d); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed source %s\n", d)
	}
	_, err = SyncSkills(st, cfg, targets, false, true, true, errOut)
	return err
}

// cmdSkillImportAll imports every local skill dir in the repo's target
// dirs into .spec/skills/ — the migration path for hand-authored agent
// skills that predate the .spec/skills layer.
func cmdSkillImportAll(st spec.Store, cfg config.Config, targets []string, out, errOut io.Writer) error {
	resolved := StringSet(SkillNames(st, cfg))
	byName := map[string][]string{}
	for _, t := range config.UnionStrings(targets, []string{".devin/skills", ".claude/skills"}) {
		for _, name := range SkillDirNames(filepath.Join(st.Root, t)) {
			if !resolved[name] {
				byName[name] = append(byName[name], filepath.Join(st.Root, t, name))
			}
		}
	}
	if len(byName) == 0 {
		fmt.Fprintln(out, "No local skills to import.")
		return nil
	}
	var names []string
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		dirs := byName[name]
		files, err := SkillFiles(dirs[0])
		if err != nil {
			return err
		}
		differ := false
		for _, other := range dirs[1:] {
			if of, _ := SkillFiles(other); !skillFilesEqual(files, of) {
				fmt.Fprintf(errOut, "skipped %s: %s and %s differ — import one explicitly\n", name, dirs[0], other)
				differ = true
			}
		}
		if differ {
			continue
		}
		if err := WriteSkillFiles(RepoSkillDir(st.Root, name), files); err != nil {
			return err
		}
		fmt.Fprintf(out, "Imported %s → %s\n", dirs[0], RepoSkillDir(st.Root, name))
		for _, d := range dirs {
			if err := removeSkillSource(st.Root, d); err != nil {
				return err
			}
		}
	}
	_, err := SyncSkills(st, cfg, targets, false, true, true, errOut)
	return err
}

// removeSkillSource deletes an imported skill's old location: git rm when
// it's tracked, plain removal otherwise.
func removeSkillSource(root, dir string) error {
	absRoot, _ := filepath.Abs(root)
	absDir, _ := filepath.Abs(dir)
	rel, err := filepath.Rel(absRoot, absDir)
	if err != nil {
		rel = dir
	}
	if exec.Command("git", "-C", root, "rm", "-rqf", "--", rel).Run() == nil {
		return nil
	}
	return os.RemoveAll(dir)
}

// trackedGeneratedSkills returns repo-relative paths that are tracked in Git
// but live under a generated skill target. Generated targets are install
// output; .spec/skills/ is repo-owned source and is never flagged. Returns
// nil when Git is unavailable or root is not a work tree, so callers can
// treat nil as "nothing to report" rather than an error.
func trackedGeneratedSkills(root string, targets []string) []string {
	return skills.TrackedGenerated(func(args ...string) ([]byte, error) {
		return git.Run(root, args...)
	}, filepath.ToSlash(filepath.Join(repo.ConfigDir, "skills")), targets)
}

// ReportTrackedGeneratedSkills prints advisory migration guidance for tracked
// generated installs, grouping by target dir. Returns the count of tracked
// files (0 means nothing to report).
func ReportTrackedGeneratedSkills(root string, targets []string, out io.Writer) int {
	return skills.ReportTrackedGenerated(out, func(args ...string) ([]byte, error) {
		return git.Run(root, args...)
	}, filepath.ToSlash(filepath.Join(repo.ConfigDir, "skills")), targets)
}
