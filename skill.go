package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Skills live in three layers:
//   - library:   <global config dir>/skills/<name>/ — shared, opt-in via skills:
//   - repo:      <root>/.spec/skills/<name>/ — repo-owned (local + forks)
//   - installed: <root>/<target>/<name>/ per resolved target dir — generated
//
// Global installs have a versioned ownership inventory. The embedded
// payloads bootstrap and update the managed operational library sources.

// agentSkillDirs maps agent names to their repo-level skill dir; agents not
// listed have no known skill-dir convention.
var agentSkillDirs = map[string]string{
	"claude":   ".claude/skills",
	"devin":    ".devin/skills",
	"codex":    ".agents/skills",
	"freehand": ".agents/skills",
	"cline":    ".agents/skills",
}

// agentGlobalSkillDirs maps agent names to their user-level skill dir
// relative to the home directory. Devin is resolved separately because its
// config home is platform-specific.
var agentGlobalSkillDirs = map[string]string{
	"claude":   ".claude/skills",
	"codex":    filepath.Join(".agents", "skills"),
	"freehand": filepath.Join(".freehand", "skills"),
	"cline":    filepath.Join(".agents", "skills"),
}

// devinConfigDirFor resolves Devin's user config directory. Devin follows
// XDG on Linux/macOS and %APPDATA% on Windows.
func devinConfigDirFor(goos, home string, getenv func(string) string) string {
	if goos == "windows" {
		if appdata := getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "devin")
		}
		return filepath.Join(home, "AppData", "Roaming", "devin")
	}
	if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "devin")
	}
	return filepath.Join(home, ".config", "devin")
}

func devinGlobalSkillDirFor(goos, home string, getenv func(string) string) string {
	return filepath.Join(devinConfigDirFor(goos, home, getenv), "skills")
}

func devinGlobalSkillDir(home string) string {
	return devinGlobalSkillDirFor(runtime.GOOS, home, os.Getenv)
}

func agentGlobalSkillDir(name, home string) (string, bool) {
	if name == "devin" {
		return devinGlobalSkillDir(home), true
	}
	if d, ok := agentGlobalSkillDirs[name]; ok {
		return filepath.Join(home, d), true
	}
	return "", false
}

func knownAgentGlobalSkillDir(name string) bool {
	if name == "devin" {
		return true
	}
	_, ok := agentGlobalSkillDirs[name]
	return ok
}

// agentGlobalSkillDirsFor returns absolute user-level skill dirs for the
// named agents — deduped, skipping names spec doesn't know.
func agentGlobalSkillDirsFor(home string, names ...string) []string {
	var dirs []string
	for _, n := range names {
		if d, ok := agentGlobalSkillDir(n, home); ok && !contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// allAgentGlobalSkillDirs returns every known user-level target, including
// Devin's platform-specific dir, for scanning former targets.
func allAgentGlobalSkillDirs(home string) []string {
	var dirs []string
	for _, d := range mapValues(agentGlobalSkillDirs) {
		dirs = append(dirs, filepath.Join(home, d))
	}
	dirs = append(dirs, devinGlobalSkillDir(home))
	sort.Strings(dirs)
	return dirs
}

var defaultSkillTargets = []string{".agents/skills", ".devin/skills", ".claude/skills"}

func skillLibraryDir() string {
	p := globalConfigPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "skills")
}

func repoSkillDir(root, name string) string {
	return filepath.Join(root, configDir, "skills", name)
}

func librarySkillDir(name string) string {
	return filepath.Join(skillLibraryDir(), name)
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// agentSkillDirsFor returns the skill dirs each named agent maps to —
// deduped, skipping names spec doesn't know.
func agentSkillDirsFor(m map[string]string, names ...string) []string {
	var dirs []string
	for _, n := range names {
		if d, ok := m[n]; ok && !contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// mapValues returns m's values, sorted, for deterministic scans.
func mapValues(m map[string]string) []string {
	var out []string
	for _, d := range m {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// skillTargets are additive: the configured agent's own dir plus every
// skill_agents dir, plus any raw dirs in skill_targets. When nothing is
// configured at all, fall back to the standard set.
func skillTargets(cfg Config) []string {
	names := append([]string{cfg.Agent}, cfg.SkillAgents...)
	targets := unionStrings(agentSkillDirsFor(agentSkillDirs, names...), cfg.SkillTargets)
	if len(targets) == 0 {
		return defaultSkillTargets
	}
	return targets
}

// skillGlobalTargets mirrors skillTargets one level up: agent dirs under
// the home dir plus raw skill_global_targets entries — all read from the
// global config file (a user-level view, repo overrides don't apply).
func skillGlobalTargets() []string {
	home, _ := os.UserHomeDir()
	raw := parseConfigFile(globalConfigPath())
	names := append([]string{strings.Trim(raw["agent"], `"'`)}, parseList(raw["skill_agents"])...)
	targets := agentGlobalSkillDirsFor(home, names...)
	for _, d := range parseList(raw["skill_global_targets"]) {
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
var managedGlobalSkillNames = []string{"spec", "spec-ready", "patterns"}

func isManagedGlobalSkill(name string) bool {
	return contains(managedGlobalSkillNames, name)
}

func managedGlobalSkillSet() map[string]bool {
	return stringSet(managedGlobalSkillNames)
}

// embeddedSkillFiles reads the complete embedded payload for one managed
// operational skill, keyed by slash-relative path inside that skill.
func embeddedSkillFiles(name string) (map[string][]byte, error) {
	files := map[string][]byte{}
	root := "skills/" + name
	err := fs.WalkDir(embeddedSkillFS, root, func(p string, d fs.DirEntry, err error) error {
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
		data, err := embeddedSkillFS.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	return files, err
}

// skillFiles returns a skill's contents keyed by slash-relative path.
// dir == "" reads the embedded spec skill for legacy callers. A missing dir is
// (nil, nil), not an error.
func skillFiles(dir string) (map[string][]byte, error) {
	if dir == "" {
		return embeddedSkillFiles("spec")
	}
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return files, err
}

func skillFilesEqual(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !bytes.Equal(b[k], v) {
			return false
		}
	}
	return true
}

// writeSkillFiles replaces dir's contents with files.
func writeSkillFiles(dir string, files map[string][]byte) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return writeSkillTree(dir, files)
}

func writeSkillTree(dir string, files map[string][]byte) error {
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := writeFileAtomic(p, data, skillFilePerm(rel)); err != nil {
			return err
		}
	}
	return nil
}

// skillFilePerm is the install mode for one skill file. Python hooks are
// executable so they can be invoked directly as well as through a Python
// interpreter.
func skillFilePerm(rel string) os.FileMode {
	if strings.HasSuffix(rel, ".py") {
		return 0o755
	}
	return 0o644
}

// repairSkillFilePerms restores generated executable bits without touching
// file contents. It reports whether any mode changed.
func repairSkillFilePerms(dir string, files map[string][]byte) (bool, error) {
	if runtime.GOOS == "windows" {
		return false, nil
	}
	changed := false
	for rel := range files {
		if !strings.HasSuffix(rel, ".py") {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		info, err := os.Stat(p)
		if err != nil {
			return changed, err
		}
		if info.Mode().Perm()&0o111 == 0 {
			if err := os.Chmod(p, skillFilePerm(rel)); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	return changed, nil
}

// skillFilePermsCurrent reports whether Python hook files in dir are
// executable. Missing files are content problems handled elsewhere; modes of
// non-hook files are user data, not generated state.
func skillFilePermsCurrent(dir string, files map[string][]byte) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	for rel := range files {
		if !strings.HasSuffix(rel, ".py") {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || info.Mode().Perm()&0o111 == 0 {
			return false
		}
	}
	return true
}

// managedSkillLibraryStatus compares one physical managed library copy with
// the binary's embedded update payload.
func managedSkillLibraryStatus(name string) string {
	embedded, _ := embeddedSkillFiles(name)
	library, err := skillFiles(librarySkillDir(name))
	switch {
	case err != nil:
		return "unreadable"
	case library == nil:
		return "missing"
	case !skillFilesEqual(library, embedded) || !skillFilePermsCurrent(librarySkillDir(name), embedded):
		return "stale"
	default:
		return "current"
	}
}

// skillFilesForSource resolves the bytes for a source, including embedded
// built-in managed skills whose source has no filesystem directory.
func skillFilesForSource(src skillSource) (map[string][]byte, error) {
	if src.kind == "built-in" {
		return embeddedSkillFiles(src.name)
	}
	return skillFiles(src.dir)
}

// skillDescForSource returns the source description without treating every
// embedded built-in as the spec skill payload.
func skillDescForSource(src skillSource) string {
	if src.kind == "built-in" {
		files, err := embeddedSkillFiles(src.name)
		if err != nil {
			return ""
		}
		meta, _ := parseFrontmatter(string(files["SKILL.md"]))
		d, _, _ := strings.Cut(metaGet(meta, "description", ""), "\n")
		const max = 80
		if len(d) > max {
			return d[:max-1] + "…"
		}
		return d
	}
	return skillDesc(src.dir)
}

// skillLinkTarget returns the symlink target for installing src at dst,
// or false when the kind must be copied (built-in — embedded, no source
// dir). repo skills link relatively when the install target is inside
// the repo (a repo move doesn't break it); targets outside root get an
// absolute link — a ../ chain to an external dir breaks if either side
// moves. library skills link absolutely.
func skillLinkTarget(root, dst string, src skillSource) (string, bool) {
	if src.dir == "" {
		return "", false
	}
	absSrc, err := filepath.Abs(src.dir)
	if err != nil {
		return "", false
	}
	if src.kind != "repo" {
		return absSrc, true
	}
	absDstDir, err := filepath.Abs(filepath.Dir(dst))
	if err != nil {
		return "", false
	}
	absRoot, err := filepath.Abs(root)
	if err != nil || !withinRoot(absRoot, absDstDir) {
		return absSrc, true
	}
	rel, err := filepath.Rel(absDstDir, absSrc)
	if err != nil {
		return "", false
	}
	return rel, true
}

// skillInstallStatus reports the state at dst for the resolved source:
// "current" (right link, or matching copy for kinds that can't link),
// "missing", "relink" (link to another source), "copied" (real dir
// matching the source — a valid link fallback, upgradeable when linking
// works), or "stale" (differs).
func skillInstallStatus(root, dst string, src skillSource, srcFiles map[string][]byte) string {
	target, linkable := skillLinkTarget(root, dst, src)
	li, err := os.Lstat(dst)
	if err != nil {
		return "missing"
	}
	if linkable && li.Mode()&os.ModeSymlink != 0 {
		if t, _ := os.Readlink(dst); t == target {
			return "current"
		}
		return "relink"
	}
	installed, err := skillFiles(dst)
	if err != nil || installed == nil {
		return "stale"
	}
	if skillFilesEqual(installed, srcFiles) {
		if !skillFilePermsCurrent(dst, srcFiles) {
			return "stale"
		}
		if linkable {
			return "copied"
		}
		return "current"
	}
	return "stale"
}

// installSkill materializes the install at dst: a symlink to the source
// dir when the kind links, else a file copy. Link failures (Windows
// privileges, cross-device) fall back to copy. Returns "linked" or
// "copied" — what was actually written.
func installSkill(root, dst string, src skillSource, srcFiles map[string][]byte) (string, error) {
	if target, ok := skillLinkTarget(root, dst, src); ok {
		if err := os.RemoveAll(dst); err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.Symlink(target, dst); err == nil {
			return "linked", nil
		}
	}
	return "copied", writeSkillFiles(dst, srcFiles)
}

func skillDirNames(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// skillSource is the resolved source for a skill name; dir == "" means the
// embedded bootstrap fallback.
type skillSource struct {
	dir  string
	kind string // "repo" | "library" | "built-in"
	name string
}

// resolveSkill applies the install-time chain: .spec/skills/<name> →
// physical library for managed operational skills → skills: entry → library →
// embedded fallback (managed operational skills only). A name in skills: whose library entry is
// gone resolves to no source (orphaned).
func resolveSkill(st Store, cfg Config, name string) skillSource {
	if d := repoSkillDir(st.Root, name); isDir(d) {
		return skillSource{dir: d, kind: "repo", name: name}
	}
	if isManagedGlobalSkill(name) {
		if d := librarySkillDir(name); isDir(d) {
			return skillSource{dir: d, kind: "library", name: name}
		}
		return skillSource{kind: "built-in", name: name}
	}
	if contains(cfg.Skills, name) {
		if d := librarySkillDir(name); isDir(d) {
			return skillSource{dir: d, kind: "library", name: name}
		}
		return skillSource{name: name}
	}
	return skillSource{name: name}
}

// resolveGlobalSkill is the global-scope resolution: user-level installs
// are always sourced from the library (or the embedded bootstrap for spec).
// Repo-owned shadowing is repo-scope only — global sync has no repo
// context, so the library is the canonical source at global scope, and a
// same-named repo-owned skill must not rewrite the expectation.
func resolveGlobalSkill(name string) skillSource {
	if d := librarySkillDir(name); isDir(d) {
		return skillSource{dir: d, kind: "library", name: name}
	}
	if isManagedGlobalSkill(name) {
		return skillSource{kind: "built-in", name: name}
	}
	return skillSource{name: name}
}

// readableSkill resolves for view/edit/refine: .spec/skills → library →
// built-in, ignoring skills: membership (a library skill needn't be
// enabled to be read or refined).
func readableSkill(st Store, name string) skillSource {
	if d := repoSkillDir(st.Root, name); isDir(d) {
		return skillSource{dir: d, kind: "repo", name: name}
	}
	if d := librarySkillDir(name); isDir(d) {
		return skillSource{dir: d, kind: "library", name: name}
	}
	if isManagedGlobalSkill(name) {
		return skillSource{kind: "built-in", name: name}
	}
	return skillSource{name: name}
}

// skillNames resolves every skill name known to the repo: .spec/skills
// entries, skills: entries, and the implicit global operational skills.
func skillNames(st Store, cfg Config) []string {
	set := managedGlobalSkillSet()
	for _, n := range skillDirNames(filepath.Join(st.Root, configDir, "skills")) {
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
func repoSkillNames(st Store) []string {
	set := map[string]bool{}
	for _, n := range skillDirNames(filepath.Join(st.Root, configDir, "skills")) {
		set[n] = true
	}
	for _, n := range configFileSkills(repoConfigPath(st.Root)) {
		// Managed operational skills are global even if a legacy or hand-written
		// skills: entry names them. A repo fork appears through the directory
		// scan above, so the config entry never changes repo-scope installation.
		if isManagedGlobalSkill(n) {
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

// skillUsesGlobalTargets reports whether a repo listing/check should audit
// name in user-level install dirs. Managed operational skills are global
// unless the repo deliberately forks them under .spec/skills/<name>.
func skillUsesGlobalTargets(st Store, repoSet, globalSet map[string]bool, name string) bool {
	if isManagedGlobalSkill(name) && !isDir(repoSkillDir(st.Root, name)) {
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
func bestSkillFiles(st Store, cfg Config, name string) (map[string][]byte, error) {
	src := resolveSkill(st, cfg, name)
	if src.dir == "" && src.kind == "" {
		// orphaned or unknown: fall back to an installed copy (resolve a
		// leftover link first — WalkDir won't descend a symlinked root)
		for _, t := range skillTargets(cfg) {
			p := filepath.Join(st.Root, t, name)
			if li, err := os.Lstat(p); err == nil && li.Mode()&os.ModeSymlink != 0 {
				if tg, err := filepath.EvalSymlinks(p); err == nil {
					p = tg
				}
			}
			if files, _ := skillFiles(p); files != nil {
				return files, nil
			}
		}
		return nil, fmt.Errorf("no skill %q", name)
	}
	srcFiles, err := skillFilesForSource(src)
	if err != nil {
		return nil, err
	}
	for _, t := range skillTargets(cfg) {
		dst := filepath.Join(st.Root, t, name)
		if li, err := os.Lstat(dst); err == nil && li.Mode()&os.ModeSymlink != 0 {
			continue // a link can't diverge from its source
		}
		installed, err := skillFiles(dst)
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
	return setConfigKeyIn(path, "skills", v)
}

func stringSet(list []string) map[string]bool {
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
		data = specSkillPayload()
	} else {
		b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			return ""
		}
		data = string(b)
	}
	meta, _ := parseFrontmatter(data)
	d, _, _ := strings.Cut(metaGet(meta, "description", ""), "\n")
	const max = 80
	if len(d) > max {
		d = d[:max-1] + "…"
	}
	return d
}

// lintSkillDir reports how a skill dir falls short of the SKILL.md
// contract: missing file or missing description. name: is display
// metadata and need not match the directory, which remains the identity.
// Notes, never hard failures.
func lintSkillDir(dir string) []string {
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return []string{"no SKILL.md"}
	}
	meta, _ := parseFrontmatter(string(data))
	var problems []string
	if metaGet(meta, "description", "") == "" {
		problems = append(problems, "SKILL.md has no description:")
	}
	return problems
}

// repoRegistryPath is the advisory list of known spec-managed repos —
// one absolute root per line, under the global config dir.
func repoRegistryPath() string {
	p := globalConfigPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "repos")
}

// registerRepo records root in the registry; best-effort and idempotent.
// Entries whose repo no longer holds a .spec dir are pruned on write.
func registerRepo(root string) {
	p := repoRegistryPath()
	if p == "" {
		return
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return
	}
	raw, _ := os.ReadFile(p)
	var lines []string
	for _, l := range outputLines(string(raw)) {
		if isDir(filepath.Join(l, configDir)) {
			lines = append(lines, l)
		}
	}
	if !contains(lines, abs) {
		lines = append(lines, abs)
	}
	content := strings.Join(lines, "\n") + "\n"
	if string(raw) == content {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	os.WriteFile(p, []byte(content), 0o644)
}

// registeredRepos returns the registry entries that still hold a spec
// dir — stale entries are silently pruned from the result.
func registeredRepos() []string {
	data, err := os.ReadFile(repoRegistryPath())
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range outputLines(string(data)) {
		if isDir(filepath.Join(line, configDir)) {
			out = append(out, line)
		}
	}
	return out
}

// reposUsingSkill returns registered repo roots whose repo-level
// skills: enables name.
func reposUsingSkill(name string) []string {
	var out []string
	for _, r := range registeredRepos() {
		if contains(configFileSkills(repoConfigPath(r)), name) {
			out = append(out, r)
		}
	}
	return out
}

// ensureRepoSkill makes .spec/skills/<name> exist: implicit adopt for a
// managed skill (drops the skills: entry), implicit copy for a library-only
// or built-in skill. Returns the repo skill dir.
func ensureRepoSkill(st Store, cfg Config, name string) (string, error) {
	dst := repoSkillDir(st.Root, name)
	if isDir(dst) {
		return dst, nil
	}
	files, err := bestSkillFiles(st, cfg, name)
	if err != nil {
		return "", err
	}
	if err := writeSkillFiles(dst, files); err != nil {
		return "", err
	}
	repoSkills := configFileSkills(repoConfigPath(st.Root))
	if contains(repoSkills, name) {
		if err := writeSkillsConfig(repoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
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
func targetDir(root, target string) string {
	if filepath.IsAbs(target) {
		return target
	}
	return filepath.Join(root, target)
}

// joinTarget joins a target dir with a skill name under the root.
func joinTarget(root, target, name string) string {
	return filepath.Join(targetDir(root, target), name)
}

// skillStatusLine describes one resolved skill across the target dirs.
// scope is "repo" or "global" for skills: entries — which level enabled them.
// The boolean results report whether the skill is usable and whether any
// actionable target state (relink/stale/missing) was shown. Matching copies
// are valid fallback installs, so they render as current in this summary.
func skillStatusLine(st Store, cfg Config, targets []string, name, scope string, width int, globalScope bool) (string, bool, bool) {
	src := resolveSkill(st, cfg, name)
	if globalScope {
		src = resolveGlobalSkill(name)
	}
	label := src.kind
	if src.kind == "repo" && contains(cfg.Skills, name) {
		label = "repo (shadowed)"
	}
	if src.kind == "library" && scope != "" {
		label = "library(" + scope + ")"
	}
	if src.kind == "" {
		label = "orphaned"
	}
	ok := src.kind != ""
	var srcFiles map[string][]byte
	if src.kind != "" {
		srcFiles, _ = skillFilesForSource(src)
	}
	// One status: "current" when every target matches the source, including
	// exact copy fallbacks — otherwise only actionable targets are named
	// (target:status). Orphans name where the leftover install still sits.
	var status string
	targetProblems := false
	if src.kind == "" {
		ok = false
		var present []string
		for _, t := range targets {
			if _, err := os.Lstat(joinTarget(st.Root, t, name)); err == nil {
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
			dst := joinTarget(st.Root, t, name)
			if s := skillInstallStatus(st.Root, dst, src, srcFiles); s != "current" && s != "copied" {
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
	if src.kind != "" {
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
func checkSkillInstalls(st Store, out io.Writer) int {
	return checkSkillInstallsScoped(st, out, checkAll)
}

func checkSkillInstallsScoped(st Store, out io.Writer, scope checkScope) int {
	problems := 0
	if scope != checkRepo {
		n, err := reconcileGlobalSkills(out, false, true, "", os.Symlink)
		problems += n
		if err != nil {
			fmt.Fprintf(out, "FAIL  %v\n", err)
			problems++
		}
	}
	if scope == checkGlobal {
		return problems
	}
	cfg := loadConfig(st.Root)
	targets := skillTargets(cfg)
	for _, n := range unknownSkillAgents(cfg) {
		fmt.Fprintf(out, "WARN  skill_agents entry %q has no known skill dir\n", n)
	}
	for _, name := range repoSkillNames(st) {
		src := resolveSkill(st, cfg, name)
		if src.kind == "" {
			problems++
			fmt.Fprintf(out, "FAIL  skill %s in skills: has no resolvable source\n", name)
			continue
		}
		srcFiles, _ := skillFilesForSource(src)
		if src.dir != "" {
			for _, p := range lintSkillDir(src.dir) {
				fmt.Fprintf(out, "WARN  %s: %s\n", src.dir, p)
			}
		}
		const verb = "spec sync"
		for _, t := range targets {
			dst := joinTarget(st.Root, t, name)
			switch status := skillInstallStatus(st.Root, dst, src, srcFiles); status {
			case "current", "copied":
			case "stale":
				problems++
				fix := verb + " --force"
				if src.kind == "built-in" {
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

// syncSkills materializes the resolved skill set into each target dir.
// force overwrites installed copies that differ from their source; without
// it they are reported stale and left alone. Returns the number of
// non-current paths.
func syncSkills(st Store, cfg Config, targets []string, force, quiet bool, out io.Writer) (int, error) {
	// generated skill dirs are install output — ensure .gitignore covers
	// them (and secrets facts) on every repo sync, not only at spec init;
	// repo-free library commands skip this (no .gitignore context).
	// Same for the agent-pointer files harnesses read at session start.
	if isDir(filepath.Join(st.Root, configDir)) {
		registerRepo(st.Root)
		if err := ensureGitignore(st.Root, targets); err != nil {
			return 0, err
		}
		pointerOut := out
		if quiet {
			pointerOut = io.Discard
		}
		if err := ensureAgentPointers(st.Root, pointerOut); err != nil {
			return 0, err
		}
		ensureSpecHooks(st.Root, out)
	}
	bad := 0
	guard := newRepoSkillGuard()
	resolved := map[string]bool{}
	for _, name := range repoSkillNames(st) {
		src := resolveSkill(st, cfg, name)
		resolved[name] = true
		if src.kind == "" {
			bad++
			fmt.Fprintf(out, "%-8s %s (in skills: but no library entry)\n", "orphaned", name)
			continue
		}
		if src.kind != "repo" {
			if err := guard.libraryAccess(name); err != nil {
				bad++
				fmt.Fprintln(out, "SKIP", err)
				continue
			}
		}
		srcFiles, err := skillFilesForSource(src)
		if err != nil {
			return bad, err
		}
		for _, t := range targets {
			dst := joinTarget(st.Root, t, name)
			if err := guard.destinationAccess(dst); err != nil {
				bad++
				fmt.Fprintln(out, "SKIP", err)
				continue
			}
			status := skillInstallStatus(st.Root, dst, src, srcFiles)
			if guard.loadErr != nil && status != "current" && status != "missing" {
				// With an opaque inventory, a former custom global target may
				// now look repo-scoped. Only replace an independently known
				// repo install in this case.
				source, _ := filepath.Abs(src.dir)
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
func pruneRepoSkillTargets(st Store, guard repoSkillGuard, targets []string, resolved map[string]bool, quiet bool, out io.Writer) error {
	inTarget := stringSet(targets)
	for _, t := range unionStrings(targets, mapValues(agentSkillDirs)) {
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
				if !quiet || isManagedGlobalSkill(name) {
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

func runRepoSync(st Store, cfg Config, targets []string, force, quiet bool, out io.Writer) error {
	bad, err := syncSkills(st, cfg, targets, force, quiet, out)
	if err != nil {
		return err
	}
	if bad > 0 {
		return fmt.Errorf("%d skill path(s) not synced", bad)
	}
	reportTrackedGeneratedSkills(st.Root, targets, out)
	return nil
}

// cmdSync is the canonical generated-integration sync: repo skills,
// generated pointers/ignore entries, and the resolved git hooks by default;
// user-level skill state with --global. `spec skill sync` remains the
// compatibility spelling and deliberately uses the same implementation.
func cmdSync(out, errOut io.Writer, args []string) error {
	global := false
	allRepos := false
	force := false
	quiet := false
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
		default:
			return fmt.Errorf("usage: spec sync [--global|--all-repos] [--force] [--quiet]")
		}
	}
	if global && allRepos {
		return fmt.Errorf("--global and --all-repos are mutually exclusive")
	}
	if allRepos {
		return syncRegisteredRepos(out, errOut, force, quiet)
	}
	if global {
		return cmdSkillGlobal(out, errOut, "sync", "", force, quiet)
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	return runRepoSync(st, cfg, skillTargets(cfg), force, quiet, out)
}

func syncRegisteredRepos(out, errOut io.Writer, force, quiet bool) error {
	roots := registeredRepos()
	failed := 0
	for _, root := range roots {
		if !quiet {
			fmt.Fprintln(out, "Syncing", root)
		}
		cfg := loadConfig(root)
		if err := runRepoSync(Store{Root: root}, cfg, skillTargets(cfg), force, quiet, out); err != nil {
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

func cmdSkill(out, errOut io.Writer, args []string) error {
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
		if !personaNamePattern.MatchString(operand2) {
			return fmt.Errorf("invalid skill name %q", operand2)
		}
	}

	if global {
		return cmdSkillGlobal(out, errOut, sub, operand, force, quiet)
	}

	st, err := mustStore()
	if err != nil {
		// library-level commands never touch repo state — run them
		// outside a spec-managed repo
		if sub == "" || sub == "library" {
			return cmdSkillLibraryList(Store{Root: ""}, loadConfig(""), out)
		}
		repoFree := library && (sub == "import" || sub == "new") ||
			(sub == "edit" || sub == "refine") && !local ||
			sub == "view"
		if !repoFree {
			return err
		}
		st = Store{Root: "."}
	}
	cfg := loadConfig(st.Root)
	targets := skillTargets(cfg)

	switch sub {
	case "library":
		return cmdSkillLibraryList(st, cfg, out)
	case "", "check":
		bad := 0
		repoSet := stringSet(configFileSkills(repoConfigPath(st.Root)))
		globalSet := stringSet(configFileSkills(globalConfigPath()))
		names := skillNames(st, cfg)
		avail := availableSkills(st, cfg)
		w := colWidth(append(append([]string{}, names...), avail...)...)
		fmt.Fprintln(out, "enabled")
		showInstallLegend := false
		for _, name := range names {
			scope := ""
			globalScope := skillUsesGlobalTargets(st, repoSet, globalSet, name)
			switch {
			case globalScope && isManagedGlobalSkill(name):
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
				rowTargets = skillGlobalTargets()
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
		scan := unionStrings(targets, mapValues(agentSkillDirs))
		locals := localSkillDirs(st, scan, stringSet(names))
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
			if src := resolveSkill(st, cfg, name); src.dir != "" && !linted[src.dir] {
				linted[src.dir] = true
				for _, p := range lintSkillDir(src.dir) {
					fmt.Fprintf(errOut, "note: skill %s: %s\n", src.dir, p)
				}
			}
		}
		for _, n := range skillDirNames(skillLibraryDir()) {
			if d := librarySkillDir(n); !linted[d] {
				for _, p := range lintSkillDir(d) {
					fmt.Fprintf(errOut, "note: skill %s: %s\n", d, p)
				}
			}
		}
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
		return runRepoSync(st, cfg, targets, force || sub == "update", quiet, out)
	}

	if operand == "" {
		if sub == "import" && !library {
			return cmdSkillImportAll(st, cfg, targets, out, errOut)
		}
		return fmt.Errorf("usage: spec skill %s <name>", sub)
	}
	if sub != "import" && !personaNamePattern.MatchString(operand) {
		return fmt.Errorf("usage: spec skill %s <name>", sub)
	}
	name := operand

	switch sub {
	case "which":
		return cmdSkillWhich(st, cfg, name, out)
	case "diff":
		diffTargets := targets
		repoSet := stringSet(configFileSkills(repoConfigPath(st.Root)))
		globalSet := stringSet(configFileSkills(globalConfigPath()))
		globalScope := skillUsesGlobalTargets(st, repoSet, globalSet, name)
		if globalScope {
			diffTargets = skillGlobalTargets()
		}
		return cmdSkillDiff(st, cfg, diffTargets, name, library, globalScope, out)
	case "view":
		src := readableSkill(st, name)
		if src.kind == "" {
			return fmt.Errorf("no skill %q", name)
		}
		data, err := os.ReadFile(filepath.Join(src.dir, "SKILL.md"))
		if src.kind == "built-in" {
			files, filesErr := embeddedSkillFiles(src.name)
			if filesErr == nil {
				data = files["SKILL.md"]
			}
		} else if err != nil {
			return fmt.Errorf("skill %q has no SKILL.md", name)
		}
		if _, err := out.Write(data); err != nil {
			return err
		}
		fmt.Fprintf(errOut, "(from %s skill)\n", src.kind)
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
func cmdSkillWhich(st Store, cfg Config, name string, out io.Writer) error {
	src := resolveSkill(st, cfg, name)
	if src.kind != "" {
		dir := src.dir
		if dir == "" {
			dir = "(embedded)"
		}
		fmt.Fprintf(out, "%s: %s %s\n", name, src.kind, dir)
		reportSkillUsers(st, name, out)
		return nil
	}
	if contains(cfg.Skills, name) {
		fmt.Fprintf(out, "%s: orphaned (in skills: but no library entry)\n", name)
		reportSkillUsers(st, name, out)
		return nil
	}
	if r := readableSkill(st, name); r.kind != "" {
		fmt.Fprintf(out, "%s: %s (not enabled) %s\n", name, r.kind, r.dir)
		reportSkillUsers(st, name, out)
		return nil
	}
	return fmt.Errorf("no skill %q", name)
}

// reportSkillUsers appends the "enabled in:" line to `which` output:
// this repo's skills:, the global skills:, and registered repos.
func reportSkillUsers(st Store, name string, out io.Writer) {
	var users []string
	cur, _ := filepath.Abs(st.Root)
	if contains(configFileSkills(repoConfigPath(st.Root)), name) {
		users = append(users, "this repo")
	}
	if contains(configFileSkills(globalConfigPath()), name) {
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
func localSkillDirs(st Store, targets []string, resolved map[string]bool) map[string][]string {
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
func unknownSkillAgents(cfg Config) []string {
	var out []string
	for _, n := range cfg.SkillAgents {
		if _, ok := agentSkillDirs[n]; !ok {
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
func cmdSkillLibraryList(st Store, cfg Config, out io.Writer) error {
	repoSet := stringSet(configFileSkills(repoConfigPath(st.Root)))
	globalSet := stringSet(configFileSkills(globalConfigPath()))
	names := skillDirNames(librarySkillDir(""))
	w := colWidth(append(append([]string{}, managedGlobalSkillNames...), names...)...)
	for _, managed := range managedGlobalSkillNames {
		desc := skillDesc(librarySkillDir(managed))
		if desc == "" {
			desc = skillDescForSource(skillSource{kind: "built-in", name: managed})
		}
		fmt.Fprintf(out, "%-*s %-16s %s\n", w, managed, "enabled (global)", desc)
	}
	for _, n := range names {
		if isManagedGlobalSkill(n) {
			continue
		}
		label := "not enabled"
		switch {
		case repoSet[n]:
			label = "enabled (repo)"
		case globalSet[n]:
			label = "enabled (global)"
		}
		fmt.Fprintf(out, "%-*s %-16s %s\n", w, n, label, skillDesc(librarySkillDir(n)))
	}
	fmt.Fprintln(out, "\nenable: 'spec skill use <name>' in a repo, 'spec skill use <name> --global' everywhere")
	return nil
}

// availableSkills lists library skills not enabled or present in the repo.
func availableSkills(st Store, cfg Config) []string {
	known := map[string]bool{}
	for _, n := range skillNames(st, cfg) {
		known[n] = true
	}
	var out []string
	for _, n := range skillDirNames(skillLibraryDir()) {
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

func cmdSkillNew(st Store, cfg Config, name string, library, noEdit bool, out, errOut io.Writer) error {
	dir := repoSkillDir(st.Root, name)
	if library {
		dir = librarySkillDir(name)
	}
	if isDir(dir) {
		return fmt.Errorf("skill %q already exists at %s", name, dir)
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(path, []byte(fmt.Sprintf(skillScaffold, name, name)), 0o644); err != nil {
		return err
	}
	if noEdit || !stdinIsTerminal() {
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
	_, err := syncSkills(st, cfg, skillTargets(cfg), false, true, errOut)
	return err
}

func cmdSkillEdit(st Store, cfg Config, name string, library, local bool, out, errOut io.Writer) error {
	var dir string
	switch {
	case library:
		dir = librarySkillDir(name)
		if !isDir(dir) {
			return fmt.Errorf("no library skill %q", name)
		}
	case local:
		var err error
		if dir, err = ensureRepoSkill(st, cfg, name); err != nil {
			return err
		}
	default:
		src := readableSkill(st, name)
		if src.kind == "" {
			return fmt.Errorf("no skill %q", name)
		}
		if src.kind == "built-in" {
			return fmt.Errorf("skill %q is built in — use spec skill edit %s --local to fork it", name, name)
		}
		dir = src.dir
	}
	path := filepath.Join(dir, "SKILL.md")
	fmt.Fprintf(out, "Opening %s with %s\n", path, cfg.EditorCommand())
	cmd := exec.Command(cfg.EditorCommand(), path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if filepath.Dir(dir) != filepath.Join(st.Root, configDir, "skills") {
		return nil // library file — nothing installed to refresh
	}
	_, err := syncSkills(st, cfg, skillTargets(cfg), false, true, errOut)
	return err
}

func cmdSkillRefine(st Store, cfg Config, name string, local bool, out, errOut io.Writer) error {
	ag, err := resolveAgentFor(cfg, designAgent)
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
		src = skillSource{dir: dir, kind: "repo", name: name}
	} else if src.kind == "" {
		return fmt.Errorf("no skill %q", name)
	}
	files, err := skillFilesForSource(src)
	if err != nil {
		return err
	}
	current := string(files["SKILL.md"])
	var prompt string
	if src.kind == "repo" {
		prompt = fmt.Sprintf(`You are improving an agent skill file (SKILL.md) named %q for this repository. The file tells the agent how to perform a task or follow a convention here.

Improve the skill below, or draft one when it is empty. Keep it focused on this repository's conventions.

Your reply is written verbatim to the file, so output ONLY the file contents: a SKILL.md document starting with a YAML frontmatter block (--- ... ---) containing name: and description: fields, then a "# " heading. No commentary, no narration, no surrounding code fences.

Current skill:
%s

%s`, name, current, repoContext(st, 50))
	} else {
		// repo-blind: a shared skill must not absorb repo specifics
		prompt = fmt.Sprintf(`You are improving a reusable agent skill file (SKILL.md) named %q, shared across repositories. The file tells the agent how to perform a task or follow a convention.

Improve the skill below, or draft one when it is empty. It must stay repository-agnostic — no project names, paths, or repo-specific conventions.

Your reply is written verbatim to the file, so output ONLY the file contents: a SKILL.md document starting with a YAML frontmatter block (--- ... ---) containing name: and description: fields, then a "# " heading. No commentary, no narration, no surrounding code fences.

Current skill:
%s`, name, current)
	}
	fmt.Fprintf(out, "Refining skill %q via %s…\n", name, ag.name)
	output, err := ag.run(prompt, st.Root, cfg.AgentTimeout)
	if err != nil {
		return err
	}
	body := skillDocFromAgentOutput(output)
	if meta, _ := parseFrontmatter(body); metaGet(meta, "name", "") == "" || metaGet(meta, "description", "") == "" {
		dumpAgentOutput(errOut, output)
		return fmt.Errorf("agent returned no valid SKILL.md — skill left unchanged")
	}
	var path string
	if src.kind == "repo" {
		path = filepath.Join(src.dir, "SKILL.md")
	} else {
		path = filepath.Join(librarySkillDir(name), "SKILL.md")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(path, []byte(body+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "Refined", path, "via", ag.name)
	if src.kind == "repo" {
		_, err := syncSkills(st, cfg, skillTargets(cfg), false, true, errOut)
		return err
	}
	return nil
}

func cmdSkillUse(st Store, cfg Config, targets []string, name string, out, errOut io.Writer) error {
	if isManagedGlobalSkill(name) {
		return fmt.Errorf("the %s skill is managed globally and always enabled", name)
	}
	repoSkills := configFileSkills(repoConfigPath(st.Root))
	if contains(repoSkills, name) {
		fmt.Fprintf(out, "Skill %q already enabled\n", name)
		return nil
	}
	if contains(configFileSkills(globalConfigPath()), name) {
		fmt.Fprintf(out, "Skill %q already enabled via global skills:\n", name)
		return nil
	}
	if !isDir(librarySkillDir(name)) {
		return fmt.Errorf("no library skill %q (see: spec skill)", name)
	}
	repoSkills = append(repoSkills, name)
	if err := writeSkillsConfig(repoConfigPath(st.Root), repoSkills); err != nil {
		return err
	}
	fmt.Fprintf(out, "Using library skill %q\n", name)
	if isDir(repoSkillDir(st.Root, name)) {
		fmt.Fprintln(errOut, "note: .spec/skills/"+name+" exists and takes precedence")
	}
	cfg.Skills = unionStrings(cfg.Skills, []string{name})
	_, err := syncSkills(st, cfg, targets, false, true, errOut)
	return err
}

func cmdSkillUnuse(st Store, cfg Config, targets []string, name string, force bool, out, errOut io.Writer) error {
	if isManagedGlobalSkill(name) {
		return fmt.Errorf("the %s skill is managed globally and always enabled", name)
	}
	repoSkills := configFileSkills(repoConfigPath(st.Root))
	if !contains(repoSkills, name) {
		if contains(configFileSkills(globalConfigPath()), name) {
			return fmt.Errorf("skill %q is enabled via global skills: — use spec skill unuse %s --global", name, name)
		}
		return fmt.Errorf("skill %q is not in skills:", name)
	}
	if contains(configFileSkills(globalConfigPath()), name) {
		// still enabled globally — the repo entry is redundant; drop it
		if err := writeSkillsConfig(repoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
			return err
		}
		fmt.Fprintf(out, "Skill %q removed from repo skills: — still enabled via global skills:\n", name)
		return nil
	}
	src := resolveSkill(st, cfg, name)
	if src.kind == "repo" {
		// Detach the library selection, not the repository-owned override.
		if err := writeSkillsConfig(repoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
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
	source, _ := filepath.Abs(librarySkillDir(name))
	_, digest, _ := inspectSkillTree(source, false)
	for _, t := range targets {
		dst := joinTarget(st.Root, t, name)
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
	if err := writeSkillsConfig(repoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
		return err
	}
	fmt.Fprintf(out, "Skill %q no longer managed\n", name)
	return nil
}

// cmdSkillRm removes a repo-owned skill and its generated installs.
// Installed copies are only removed while they still match the source —
// a differing copy is a fork and needs --force. --library removes the
// library entry instead (enabled repos then report it orphaned).
func cmdSkillRm(st Store, cfg Config, targets []string, name string, library, force bool, out, errOut io.Writer) error {
	if library {
		lib := librarySkillDir(name)
		if !isDir(lib) {
			return fmt.Errorf("no library skill %q", name)
		}
		if contains(configFileSkills(repoConfigPath(st.Root)), name) {
			fmt.Fprintf(errOut, "note: %s is enabled here — this repo will report it orphaned\n", name)
		}
		if contains(configFileSkills(globalConfigPath()), name) {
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
	dir := repoSkillDir(st.Root, name)
	if !isDir(dir) {
		if contains(cfg.Skills, name) {
			return fmt.Errorf("skill %q is managed — use spec skill unuse %s", name, name)
		}
		return fmt.Errorf("no repo skill %q (see: spec skill)", name)
	}
	srcFiles, _ := skillFiles(dir)
	for _, t := range targets {
		dst := filepath.Join(st.Root, t, name)
		li, err := os.Lstat(dst)
		if err != nil || li.Mode()&os.ModeSymlink != 0 {
			continue // absent, or a generated link — removal only unlinks it
		}
		installed, _ := skillFiles(dst)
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
	if isManagedGlobalSkill(name) {
		fmt.Fprintf(errOut, "note: %s reverts to the managed global skill\n", name)
	}
	fmt.Fprintf(out, "Removed skill %q\n", name)
	return nil
}

func cmdSkillAdopt(st Store, cfg Config, targets []string, name string, out, errOut io.Writer) error {
	if isDir(repoSkillDir(st.Root, name)) {
		return fmt.Errorf(".spec/skills/%s already exists — it is already repo-owned", name)
	}
	files, err := bestSkillFiles(st, cfg, name)
	if err != nil {
		return fmt.Errorf("skill %q is not managed (nothing to adopt)", name)
	}
	if !contains(cfg.Skills, name) && !isManagedGlobalSkill(name) && !isDir(librarySkillDir(name)) {
		return fmt.Errorf("skill %q is not managed (nothing to adopt)", name)
	}
	if err := writeSkillFiles(repoSkillDir(st.Root, name), files); err != nil {
		return err
	}
	repoSkills := configFileSkills(repoConfigPath(st.Root))
	if contains(repoSkills, name) {
		if err := writeSkillsConfig(repoConfigPath(st.Root), withoutSkill(repoSkills, name)); err != nil {
			return err
		}
	}
	if contains(configFileSkills(globalConfigPath()), name) {
		fmt.Fprintln(errOut, "note: still in global skills: — the repo copy shadows the library one")
	}
	fmt.Fprintf(out, "Adopted skill %q → %s\n", name, repoSkillDir(st.Root, name))
	_, err = syncSkills(st, cfg, targets, false, true, errOut)
	return err
}

func cmdSkillPush(st Store, name string, force bool, out, errOut io.Writer) error {
	repoDir := repoSkillDir(st.Root, name)
	if !isDir(repoDir) {
		return fmt.Errorf("no repo skill %q (push works on .spec/skills/<name>; adopt a managed skill first)", name)
	}
	repoFiles, err := skillFiles(repoDir)
	if err != nil {
		return err
	}
	libDir := librarySkillDir(name)
	libFiles, err := skillFiles(libDir)
	if err != nil {
		return err
	}
	var pushed bool
	switch {
	case libFiles == nil:
		if err := writeSkillFiles(libDir, repoFiles); err != nil {
			return err
		}
		pushed = true
	case skillFilesEqual(libFiles, repoFiles):
		fmt.Fprintf(out, "Skill %q already in sync with the library\n", name)
	case !force:
		return fmt.Errorf("library skill %q differs — --force to overwrite the shared copy", name)
	default:
		if err := writeSkillFiles(libDir, repoFiles); err != nil {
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
func skillImportSources(st Store, name string) []string {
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

func cmdSkillImport(st Store, cfg Config, targets []string, source, sel string, library bool, out, errOut io.Writer) error {
	var srcDir, skillName string
	var extraInRepo []string // other repo dirs holding the same skill
	src := source
	var cloned bool
	if !isDir(src) && isGitURL(src) {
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
	if isDir(src) {
		switch repoSkillsDir := filepath.Join(src, configDir, "skills"); {
		case isDir(repoSkillsDir):
			// a spec-managed repo root — pick one of its repo skills
			names := skillDirNames(repoSkillsDir)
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
			if !isDir(cand) {
				continue
			}
			if srcDir == "" {
				srcDir = cand
			} else if withinRoot(st.Root, cand) {
				extraInRepo = append(extraInRepo, cand)
			}
		}
		if srcDir == "" {
			return fmt.Errorf("no skill dir named %q in the usual locations (pass a path or git URL)", source)
		}
	}
	if !personaNamePattern.MatchString(skillName) {
		return fmt.Errorf("invalid skill name %q", skillName)
	}
	dst := repoSkillDir(st.Root, skillName)
	if library {
		dst = librarySkillDir(skillName)
	}
	if isDir(dst) {
		return fmt.Errorf("skill %q already exists at %s", skillName, dst)
	}
	files, err := skillFiles(srcDir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s contains no files", srcDir)
	}
	if err := writeSkillFiles(dst, files); err != nil {
		return err
	}
	fmt.Fprintf(out, "Imported %s → %s\n", srcDir, dst)
	if library {
		return nil
	}
	// a source inside the repo is a migration: remove it (git rm when
	// tracked) and let sync regenerate the installed copy from .spec/skills
	for _, d := range append([]string{srcDir}, extraInRepo...) {
		if !withinRoot(st.Root, d) {
			continue // ~/ copies stay put
		}
		if d != srcDir {
			if other, _ := skillFiles(d); !skillFilesEqual(files, other) {
				fmt.Fprintf(errOut, "note: %s differs — left in place\n", d)
				continue
			}
		}
		if err := removeSkillSource(st.Root, d); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed source %s\n", d)
	}
	_, err = syncSkills(st, cfg, targets, false, true, errOut)
	return err
}

// cmdSkillImportAll imports every local skill dir in the repo's target
// dirs into .spec/skills/ — the migration path for hand-authored agent
// skills that predate the .spec/skills layer.
func cmdSkillImportAll(st Store, cfg Config, targets []string, out, errOut io.Writer) error {
	resolved := stringSet(skillNames(st, cfg))
	byName := map[string][]string{}
	for _, t := range unionStrings(targets, []string{".devin/skills", ".claude/skills"}) {
		for _, name := range skillDirNames(filepath.Join(st.Root, t)) {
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
		files, err := skillFiles(dirs[0])
		if err != nil {
			return err
		}
		differ := false
		for _, other := range dirs[1:] {
			if of, _ := skillFiles(other); !skillFilesEqual(files, of) {
				fmt.Fprintf(errOut, "skipped %s: %s and %s differ — import one explicitly\n", name, dirs[0], other)
				differ = true
			}
		}
		if differ {
			continue
		}
		if err := writeSkillFiles(repoSkillDir(st.Root, name), files); err != nil {
			return err
		}
		fmt.Fprintf(out, "Imported %s → %s\n", dirs[0], repoSkillDir(st.Root, name))
		for _, d := range dirs {
			if err := removeSkillSource(st.Root, d); err != nil {
				return err
			}
		}
	}
	_, err := syncSkills(st, cfg, targets, false, true, errOut)
	return err
}

// withinRoot reports whether dir is inside the repo.
func withinRoot(root, dir string) bool {
	absRoot, _ := filepath.Abs(root)
	absDir, _ := filepath.Abs(dir)
	rel, err := filepath.Rel(absRoot, absDir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
	if _, err := runGit(root, "rev-parse", "--is-inside-work-tree"); err != nil {
		return nil
	}
	// Map each in-repo generated target dir (slash, root-relative) to itself;
	// skip absolute/out-of-repo targets and anything that resolves to the
	// repo-owned source dir.
	prefixes := map[string]bool{}
	sourceDir := filepath.ToSlash(filepath.Join(configDir, "skills"))
	for _, t := range targets {
		if filepath.IsAbs(t) {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(t))
		if clean == "." || clean == sourceDir || strings.HasPrefix(clean, sourceDir+"/") {
			continue
		}
		prefixes[clean+"/"] = true
	}
	if len(prefixes) == 0 {
		return nil
	}
	out, err := runGit(root, "ls-files", "-z")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var found []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" {
			continue
		}
		for prefix := range prefixes {
			if strings.HasPrefix(p, prefix) {
				if !seen[p] {
					seen[p] = true
					found = append(found, p)
				}
				break
			}
		}
	}
	sort.Strings(found)
	return found
}

// reportTrackedGeneratedSkills prints advisory migration guidance for tracked
// generated installs, grouping by target dir. Returns the count of tracked
// files (0 means nothing to report).
func reportTrackedGeneratedSkills(root string, targets []string, out io.Writer) int {
	files := trackedGeneratedSkills(root, targets)
	if len(files) == 0 {
		return 0
	}
	byTarget := map[string][]string{}
	for _, f := range files {
		for _, t := range targets {
			if filepath.IsAbs(t) {
				continue
			}
			prefix := filepath.ToSlash(filepath.Clean(t)) + "/"
			if strings.HasPrefix(f, prefix) {
				byTarget[prefix] = append(byTarget[prefix], f)
				break
			}
		}
	}
	for _, prefix := range sortedKeys(byTarget) {
		paths := byTarget[prefix]
		fmt.Fprintf(out, "WARN  %d tracked file(s) under generated skill target %s — install output should not be committed\n", len(paths), strings.TrimSuffix(prefix, "/"))
		fmt.Fprintf(out, "      inspect: spec skill diff <name>; untrack: git rm -r --cached %s; keep %s tracked\n", strings.TrimSuffix(prefix, "/"), filepath.ToSlash(filepath.Join(configDir, "skills")))
	}
	return len(files)
}
