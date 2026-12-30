package cmdskill

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/blindly/spec/internal/buildinfo"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/skills"
	"github.com/blindly/spec/internal/spec"
)

func skillStamp() string {
	if buildinfo.Version != "dev" {
		return strings.TrimPrefix(buildinfo.Version, "v")
	}
	return strings.TrimSpace(buildinfo.Stamp)
}

func skillStampParts(stamp string) []string {
	m := buildinfo.StampPattern.FindStringSubmatch(stamp)
	if len(m) != 5 || m[0] != stamp || m[4] == "" {
		return nil
	}
	for _, part := range m[1:] {
		if _, err := strconv.Atoi(part); err != nil {
			return nil
		}
	}
	return m[1:]
}

func olderSkillStamp(a, b string) bool {
	x, y := skillStampParts(a), skillStampParts(b)
	if x == nil || y == nil {
		return false
	}
	for i := range x {
		if a, b := buildinfo.Atoi(x[i]), buildinfo.Atoi(y[i]); a != b {
			return a < b
		}
	}
	return false
}

type skillInventory = skills.Inventory

type managedSkillProof = skills.ManagedProof

type skillInstallProof = skills.InstallProof

const skillInventoryFormat = skills.InventoryFormat

func validSkillDigest(s string) bool { return skills.ValidDigest(s) }

func skillInventoryPath() string {
	return filepath.Join(filepath.Dir(skillLibraryDir()), "skill-ownership.json")
}

func loadSkillInventory() (inv skillInventory, raw []byte, err error) {
	p := skillInventoryPath()
	if skillLibraryDir() == "" {
		return inv, nil, fmt.Errorf("no global skill library configured; skipping global skill work")
	}
	info, err := os.Lstat(p)
	if os.IsNotExist(err) {
		return skillInventory{Format: skillInventoryFormat, Sources: map[string]managedSkillProof{}, Installs: map[string]skillInstallProof{}}, nil, nil
	}
	invalid := func(reason string) (skillInventory, []byte, error) {
		return skillInventory{}, nil, fmt.Errorf("%s: %s; inspect the metadata before retrying", p, reason)
	}
	if err != nil {
		return invalid(fmt.Sprintf("unreadable skill metadata (%v)", err))
	}
	if !info.Mode().IsRegular() {
		return invalid("skill metadata is not a regular file")
	}
	raw, err = os.ReadFile(p)
	if err != nil {
		return invalid(fmt.Sprintf("unreadable skill metadata (%v)", err))
	}
	var header struct{ Format int }
	if err := json.Unmarshal(raw, &header); err != nil {
		return invalid(fmt.Sprintf("malformed skill metadata (%v)", err))
	}
	if err := checkInventoryObjectKeys(json.NewDecoder(bytes.NewReader(raw)), 0); err != nil {
		return invalid(fmt.Sprintf("malformed skill metadata (%v)", err))
	}
	if header.Format != skillInventoryFormat {
		return skillInventory{}, nil, fmt.Errorf("%s: unsupported skill metadata format %d (supports %d); use a compatible spec binary (upgrade for newer formats)", p, header.Format, skillInventoryFormat)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&inv); err != nil {
		return invalid(fmt.Sprintf("malformed or unsupported skill metadata (%v)", err))
	}
	if inv.Installs == nil || inv.Sources == nil {
		return invalid("malformed skill metadata (missing inventory maps)")
	}
	for name, src := range inv.Sources {
		if !repo.PersonaNamePattern.MatchString(name) || !validSkillDigest(src.Digest) || skillStampParts(src.Stamp) == nil {
			return invalid(fmt.Sprintf("invalid operational source %q", name))
		}
	}
	for dst, install := range inv.Installs {
		if !filepath.IsAbs(dst) || filepath.Clean(dst) != dst || filepath.Base(dst) != install.Name ||
			!repo.PersonaNamePattern.MatchString(install.Name) || install.Scope != "global" ||
			!(install.Form == "link" && install.Identity != "" && !strings.ContainsRune(install.Identity, 0) ||
				install.Form == "copy" && validSkillDigest(install.Identity)) {
			return invalid(fmt.Sprintf("unrecognized install record for %q", dst))
		}
	}
	return inv, raw, nil
}

// A duplicate key (including another spelling of "format") must not
// shadow a record or allow a newer inventory to be read as an older one.
func checkInventoryObjectKeys(dec *json.Decoder, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return nil
	}
	keys := map[string]bool{}
	for dec.More() {
		if tok == json.Delim('{') {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			k := key.(string)
			if depth != 1 { // the inventory maps use case-sensitive names and paths
				k = strings.ToLower(k)
			}
			if keys[k] {
				return fmt.Errorf("duplicate key %q", key)
			}
			keys[k] = true
		}
		if err := checkInventoryObjectKeys(dec, depth+1); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

func saveSkillInventory(inv skillInventory, previous []byte) error {
	data, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if bytes.Equal(data, previous) {
		return nil
	}
	path := skillInventoryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return spec.WriteFileAtomic(path, data, 0o600)
}

func inspectSkillTree(dir string, modes bool) (map[string][]byte, string, error) {
	return skills.InspectTree(dir, modes)
}

func hashSkillTree(files map[string][]byte, dirs map[string]bool, modes map[string]fs.FileMode) string {
	return skills.HashTree(files, dirs, modes)
}

func embeddedSkillDigest(files map[string][]byte) string { return skills.EmbeddedDigest(files) }

func knownLegacySkillDigest(name, digest string) bool {
	return skills.KnownLegacyDigest(name, digest)
}

func possibleLegacyInstall(dst, source string, sourceDigest string) bool {
	return skills.PossibleLegacyInstall(dst, source, sourceDigest)
}

// Byte equality alone would adopt a pre-inventory copy with local chmod
// changes. Legacy writers set these file modes explicitly (directory modes
// can vary with umask). Windows does not preserve the same permission bits.
func legacyGlobalInstall(dst, source, digest string, actual skillInstallProof) bool {
	if actual.Form == "link" {
		return skillLinkUsesSource(dst, actual.Identity, source)
	}
	files, installed, err := inspectSkillTree(dst, false)
	if err != nil || digest == "" || installed != digest {
		return false
	}
	if runtime.GOOS != "windows" {
		for rel := range files {
			info, err := os.Lstat(filepath.Join(dst, filepath.FromSlash(rel)))
			if err != nil || info.Mode().Perm() != skillFilePerm(rel) || info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
				return false
			}
		}
	}
	return true
}

func absoluteSkillLink(dst, link string) string { return skills.AbsoluteSkillLink(dst, link) }

func skillLinkUsesSource(dst, link, source string) bool {
	return skills.LinkUsesSource(dst, link, source)
}

func measureSkillInstall(dst, name string) (skillInstallProof, error) {
	return skills.MeasureInstall(dst, name)
}

func canonicalSkillDir(dir string) (string, error) { return skills.CanonicalDir(dir) }

func skillPathsOverlap(a, b string) bool { return skills.PathsOverlap(a, b) }

// Only called after the path was established as missing or still owned.
func installGlobalSkill(dst, source string, files map[string][]byte, copyOnly, missing bool, symlink func(string, string) error) error {
	if !copyOnly {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := symlink(source, dst); err == nil {
			return nil
		} else if os.IsExist(err) {
			return err
		}
	}
	if missing {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Mkdir(dst, 0o755); err != nil {
			return err
		}
		return writeSkillTree(dst, files)
	}
	return WriteSkillFiles(dst, files)
}

func globalSkillFindingsForBlockedInventory(out io.Writer, err error) {
	fmt.Fprintf(out, "FAIL  %v\n", err)
	for _, name := range config.UnionStrings(managedGlobalSkillNames, config.ConfigFileSkills(config.GlobalConfigPath())) {
		if !repo.PersonaNamePattern.MatchString(name) {
			continue
		}
		fmt.Fprintf(out, "SKIP  %s (skill metadata cannot be interpreted)\n", LibrarySkillDir(name))
		for _, target := range SkillGlobalTargets() {
			fmt.Fprintf(out, "SKIP  %s (skill metadata cannot be interpreted)\n", filepath.Join(target, name))
		}
	}
	fmt.Fprintln(out, "SKIP  global pruning (ownership of other or former targets cannot be determined)")
}

const inspectSkillPath = "; inspect the affected path (left untouched)"

const repairGlobalSkill = "; run 'spec sync --global' with a compatible binary to repair"

// Audit only desired paths and inventory records (including former targets).
// For an explicit unuse, also check the active paths of the skill being
// disabled, since an ambiguous install can block safe detachment.
func collectGlobalSkillPaths(inv skillInventory, globalConfig string, skills []string, onlyRemove string, fail func(string, string)) map[string]map[string]bool {
	active := map[string]bool{}
	for _, target := range SkillGlobalTargets() {
		dir, err := canonicalSkillDir(target)
		if err != nil {
			fail(target, "cannot determine target directory: "+err.Error()+inspectSkillPath)
			continue
		}
		active[dir] = true
	}

	byName := map[string]map[string]bool{} // name -> path -> desired
	add := func(name, dst string, desired bool) {
		if onlyRemove != "" && name != onlyRemove {
			return
		}
		if byName[name] == nil {
			byName[name] = map[string]bool{}
		}
		byName[name][dst] = byName[name][dst] || desired
	}
	for _, name := range config.UnionStrings(managedGlobalSkillNames, skills) {
		if !repo.PersonaNamePattern.MatchString(name) {
			fail(globalConfig, fmt.Sprintf("invalid skill name %q (skipped)", name))
			continue
		}
		for t := range active {
			add(name, filepath.Join(t, name), onlyRemove == "")
		}
	}
	for dst, proof := range inv.Installs {
		add(proof.Name, dst, false)
	}
	for name := range inv.Sources {
		if onlyRemove == "" && byName[name] == nil {
			byName[name] = map[string]bool{}
		}
	}
	return byName
}

func planManagedSkillSource(name, source, digest string, sourceErr error, prior managedSkillProof, recorded, migrating bool) (files map[string][]byte, refresh, repairPerms bool, blocked string, err error) {
	files, err = EmbeddedSkillFiles(name)
	if err != nil {
		return
	}
	want := embeddedSkillDigest(files)
	switch {
	case sourceErr != nil && !os.IsNotExist(sourceErr):
		blocked = "unreadable managed source: " + sourceErr.Error() + inspectSkillPath
	case digest != "" && digest != want && recorded && digest == prior.Digest &&
		skillStampParts(prior.Stamp) != nil && olderSkillStamp(skillStamp(), prior.Stamp):
		blocked = "newer managed skill payload from spec " + prior.Stamp + "; upgrade this binary"
	case digest != "" && digest != want &&
		!(recorded && digest == prior.Digest) &&
		!(migrating && knownLegacySkillDigest(name, digest)):
		blocked = "stale managed source with ambiguous ownership or payload version" + inspectSkillPath
	case skillStampParts(skillStamp()) == nil:
		blocked = "running binary has no valid build stamp; use a versioned spec build"
	default:
		refresh = digest != want
		repairPerms = !refresh && !skillFilePermsCurrent(source, files)
	}
	return
}

// The inventory is loaded before reading payloads or writing configuration.
// An unreadable format may refer to any source or target, so global work
// stops as a unit. With a readable inventory, failures are isolated by path.
func reconcileGlobalSkills(out io.Writer, apply, quiet bool, onlyRemove string, symlink func(string, string) error) (int, error) {
	inv, raw, err := loadSkillInventory()
	if err != nil {
		globalSkillFindingsForBlockedInventory(out, err)
		return 1, nil
	}
	library, err := canonicalSkillDir(skillLibraryDir())
	if err != nil {
		return 0, fmt.Errorf("%s: cannot determine skill library path: %w", skillLibraryDir(), err)
	}
	globalConfig := config.GlobalConfigPath()
	if _, err := os.ReadFile(globalConfig); err != nil && !os.IsNotExist(err) {
		return 0, fmt.Errorf("%s: cannot read global skill configuration; skipped global skill work: %w", globalConfig, err)
	}
	storageDir, err := canonicalSkillDir(filepath.Dir(globalConfig))
	if err != nil {
		return 0, fmt.Errorf("%s: cannot determine global spec storage path: %w", globalConfig, err)
	}
	problems := 0
	fail := func(path, condition string) {
		fmt.Fprintf(out, "FAIL  %s: %s\n", path, condition)
		problems++
	}
	warn := func(path, condition string) {
		fmt.Fprintf(out, "WARN  %s: %s\n", path, condition)
	}
	skills := config.ConfigFileSkills(globalConfig)
	byName := collectGlobalSkillPaths(inv, globalConfig, skills, onlyRemove, fail)

	removals := map[string]skillInstallProof{}
	for _, name := range sortedKeys(byName) {
		paths := byName[name]
		source := filepath.Join(library, name)
		managed := IsManagedGlobalSkill(name)
		priorSource, hasSourceProof := inv.Sources[name]
		var blocked string
		if hasSourceProof && !managed {
			blocked = "unrecognized operational skill; use a binary that supports it (upgrade if newer)"
		} else if hasSourceProof && olderSkillStamp(skillStamp(), priorSource.Stamp) {
			blocked = "newer managed skill payload from spec " + priorSource.Stamp + "; upgrade this binary"
		}
		if blocked != "" {
			fail(source, blocked)
			for _, dst := range sortedKeys(paths) {
				fail(dst, "skipped because "+source+": "+blocked)
			}
			continue
		}
		var files map[string][]byte
		var sourceDigest string
		var sourceErr error
		// No source is needed for pruning a recorded obsolete install.
		if managed || contains(skills, name) {
			files, sourceDigest, sourceErr = inspectSkillTree(source, false)
		}
		var refresh, repairPerms bool
		if managed && onlyRemove == "" {
			files, refresh, repairPerms, blocked, err = planManagedSkillSource(name, source, sourceDigest, sourceErr, priorSource, hasSourceProof, raw == nil)
			if err != nil {
				return problems, err
			}
		} else if sourceErr != nil && onlyRemove == "" {
			blocked = fmt.Sprintf("skill %s in skills: has no resolvable source (%v)", name, sourceErr) + inspectSkillPath
		}
		if blocked != "" {
			fail(source, blocked)
			for _, dst := range sortedKeys(paths) {
				fail(dst, "skipped because of source at "+source)
			}
			continue
		}

		if managed && sourceDigest == "" && !hasSourceProof {
			// Older installs could copy the embedded payload before seeding
			// a library source. Adopt exact matches, not arbitrary old bytes.
			sourceDigest = embeddedSkillDigest(files)
		}
		// Inventory creation is the system-wide migration, but newly reserved
		// operational names also migrate later: an inventory written before the
		// name existed cannot contain its source proof. Exact links/copies can
		// still prove ownership without changing their form.
		legacyMigration := raw == nil || (managed && !hasSourceProof)
		good := true
		for _, dst := range sortedKeys(paths) {
			desired := paths[dst]
			parent, err := canonicalSkillDir(filepath.Dir(dst))
			if err != nil || parent != filepath.Dir(dst) || skillPathsOverlap(dst, storageDir) || skillPathsOverlap(dst, library) {
				fail(dst, "destination overlaps spec storage or its parent no longer resolves to the recorded target"+inspectSkillPath)
				good = false
				continue
			}
			proof, recorded := inv.Installs[dst]
			// Use Lstat on the destination itself: a broken symlink is not missing.
			_, err = os.Lstat(dst)
			missing := os.IsNotExist(err)
			if err != nil && !missing {
				fail(dst, "cannot inspect install: "+err.Error()+inspectSkillPath)
				good = false
				continue
			}
			if !desired && missing {
				delete(inv.Installs, dst)
				continue
			}
			if !missing {
				actual, err := measureSkillInstall(dst, name)
				switch {
				case recorded && err == nil && actual == proof &&
					(proof.Form != "link" || skillLinkUsesSource(dst, proof.Identity, source)):
				case !recorded && err == nil && (desired || onlyRemove != "") && legacyMigration &&
					legacyGlobalInstall(dst, source, sourceDigest, actual):
					proof = actual // adopt without changing a working install or its form
				default:
					condition := "unknown or unexpected install; ownership cannot be verified"
					if recorded && proof.Form == "copy" && actual.Form == "copy" {
						condition = "stale or locally changed copy; ownership cannot be verified"
					}
					fail(dst, condition+inspectSkillPath)
					good = false
					continue
				}
			}
			if !desired {
				if !apply {
					fail(dst, "obsolete verified managed install"+repairGlobalSkill)
				} else {
					removals[dst] = proof
				}
				continue
			}
			if missing && !apply {
				fail(dst, "missing managed install"+repairGlobalSkill)
				continue
			}
			if !missing && proof.Form == "copy" {
				installed, _, err := inspectSkillTree(dst, false)
				if err != nil {
					return problems, err
				}
				if !skillFilesEqual(installed, files) || !skillFilePermsCurrent(dst, files) {
					if !apply {
						fail(dst, "stale verified managed copy"+repairGlobalSkill)
						continue
					}
					if err := installGlobalSkill(dst, source, files, true, false, symlink); err != nil {
						return problems, err
					}
					proof, err = measureSkillInstall(dst, name)
					if err != nil {
						return problems, err
					}
				}
			}
			if missing {
				if err := installGlobalSkill(dst, source, files, recorded && proof.Form == "copy", true, symlink); err != nil {
					return problems, err
				}
				proof, err = measureSkillInstall(dst, name)
				if err != nil {
					return problems, err
				}
			}
			inv.Installs[dst] = proof
			if !quiet {
				fmt.Fprintf(out, "%-6s %s (%s)\n", "managed", dst, proof.Form)
			}
		}
		if managed && onlyRemove == "" {
			if apply {
				if refresh {
					if err := WriteSkillFiles(source, files); err != nil {
						return problems, err
					}
				} else if repairPerms {
					if _, err := repairSkillFilePerms(source, files); err != nil {
						return problems, err
					}
				}
				// Advance the writer stamp even when the bytes did not
				// change: a future downgrade may carry an intermediate
				// payload, e.g. after a subsequent payload revert.
				inv.Sources[name] = managedSkillProof{Stamp: skillStamp(), Digest: embeddedSkillDigest(files)}
			} else if refresh || repairPerms {
				condition := "stale managed source"
				if os.IsNotExist(sourceErr) {
					condition = "missing managed source"
				}
				fail(source, condition+repairGlobalSkill)
			}
			// Older binaries use skills: as their resolved set. They ignore the
			// inventory, but leave resolved skill paths out of pruning.
			if good && name != "spec" && !contains(skills, name) {
				if apply {
					skills = append(skills, name)
					if err := writeGlobalSkillsConfig(globalConfig, skills); err != nil {
						return problems, err
					}
				} else {
					warn(globalConfig, "missing legacy global enablement for "+name+repairGlobalSkill)
				}
			}
		}
	}
	if apply && (onlyRemove == "" || problems == 0) {
		for _, dst := range sortedKeys(removals) {
			actual, err := measureSkillInstall(dst, removals[dst].Name)
			if err != nil || actual != removals[dst] {
				fail(dst, "install changed before cleanup"+inspectSkillPath)
				continue
			}
			if err := os.RemoveAll(dst); err != nil {
				return problems, err
			}
			delete(inv.Installs, dst)
			fmt.Fprintln(out, "removed", dst)
		}
		if err := saveSkillInventory(inv, raw); err != nil {
			return problems, err
		}
	}
	return problems, nil
}

func writeGlobalSkillsConfig(config string, skills []string) error {
	if info, err := os.Lstat(config); err == nil && info.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(config)
		if err != nil {
			return fmt.Errorf("%s: cannot resolve global config: %w", config, err)
		}
		config = resolved // preserve a dotfile manager's symlink
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if info, err := os.Stat(config); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s: global config is not a regular file", config)
	}
	if _, err := os.ReadFile(config); err != nil && !os.IsNotExist(err) {
		return err
	}
	return writeSkillsConfig(config, skills)
}

// Global force never bypasses the ownership gate (including for `update`).
func CmdSkillGlobal(out, errOut io.Writer, sub, name string, _, quiet bool) error {
	switch sub {
	case "", "check", "sync", "update", "use", "unuse":
	default:
		return fmt.Errorf("usage: spec skill [check|sync|use|unuse <name>] --global")
	}
	cfg := config.LoadConfig("")
	if err := cfg.ListError(); err != nil {
		return err
	}
	configPath := config.GlobalConfigPath()
	skills := cfg.Skills
	if sub == "use" || sub == "unuse" {
		if !repo.PersonaNamePattern.MatchString(name) {
			return fmt.Errorf("usage: spec skill %s <name> --global", sub)
		}
		if IsManagedGlobalSkill(name) {
			return fmt.Errorf("the %s skill is managed globally and always enabled", name)
		}
		inv, _, err := loadSkillInventory()
		if err != nil {
			globalSkillFindingsForBlockedInventory(out, err)
			return fmt.Errorf("global skill %s skipped", sub)
		}
		if _, operational := inv.Sources[name]; operational {
			return fmt.Errorf("%s: unrecognized operational skill; use a binary that supports it", LibrarySkillDir(name))
		}
	}
	if sub == "use" && !contains(skills, name) {
		if !IsDir(LibrarySkillDir(name)) {
			return fmt.Errorf("no library skill %q (see: spec skill library)", name)
		}
		if err := writeGlobalSkillsConfig(configPath, append(skills, name)); err != nil {
			return err
		}
	}
	remove := ""
	if sub == "unuse" {
		if !contains(skills, name) {
			return fmt.Errorf("skill %q is not in global skills:", name)
		}
		remove = name
	}
	apply := sub != "" && sub != "check"
	n, err := reconcileGlobalSkills(out, apply, quiet, remove, os.Symlink)
	if err != nil {
		return err
	}
	if sub == "sync" {
		ReportDormantSkillGates(spec.Store{}, cfg, out)
	}
	if n > 0 {
		return fmt.Errorf("%d global skill issue(s); see findings above", n)
	}
	if sub == "unuse" {
		if err := writeGlobalSkillsConfig(configPath, withoutSkill(skills, name)); err != nil {
			return err
		}
		fmt.Fprintf(out, "Skill %q no longer managed globally\n", name)
	} else if sub == "use" {
		fmt.Fprintf(out, "Using library skill %q globally\n", name)
	}
	return nil
}

// Shared library evidence must not be used to claim files in another
// install scope, even if a repo target aliases a user-level directory.
type repoSkillGuard struct {
	inventory skillInventory
	loadErr   error
	protected []string
}

func newRepoSkillGuard() repoSkillGuard {
	inv, _, err := loadSkillInventory()
	g := repoSkillGuard{inventory: inv, loadErr: err}
	targets := SkillGlobalTargets()
	if home, err := os.UserHomeDir(); err == nil {
		targets = append(targets, allAgentGlobalSkillDirs(home)...)
	}
	if config := config.GlobalConfigPath(); config != "" {
		targets = append(targets, filepath.Dir(config))
	}
	for _, p := range targets {
		if dir, err := canonicalSkillDir(p); err == nil {
			g.protected = append(g.protected, dir)
		}
	}
	for p := range inv.Installs {
		g.protected = append(g.protected, p)
	}
	return g
}

func (g repoSkillGuard) libraryAccess(name string) error {
	if g.loadErr != nil {
		return fmt.Errorf("%s: skipping library-backed skill work: %w", LibrarySkillDir(name), g.loadErr)
	}
	if proof, recorded := g.inventory.Sources[name]; recorded && (!IsManagedGlobalSkill(name) || olderSkillStamp(skillStamp(), proof.Stamp)) {
		return fmt.Errorf("%s: unsupported managed source; use a compatible spec binary", LibrarySkillDir(name))
	}
	return nil
}

func (g repoSkillGuard) destinationAccess(path string) error {
	parent, err := canonicalSkillDir(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("%s: cannot determine repository install path: %w", path, err)
	}
	abs := filepath.Join(parent, filepath.Base(path))
	for _, p := range g.protected {
		if skillPathsOverlap(p, abs) {
			return fmt.Errorf("%s: overlaps user-level skill state at %s; use the appropriate global command", path, p)
		}
	}
	return nil
}

func repoLegacySkillInstall(st spec.Store, guard repoSkillGuard, dst, name string) (bool, error) {
	if source := RepoSkillDir(st.Root, name); IsDir(source) {
		abs, _ := filepath.Abs(source)
		_, digest, _ := inspectSkillTree(source, false)
		return possibleLegacyInstall(dst, abs, digest), nil
	}
	if err := guard.libraryAccess(name); err != nil {
		return false, err
	}
	source, _ := filepath.Abs(LibrarySkillDir(name))
	_, digest, _ := inspectSkillTree(source, false)
	if possibleLegacyInstall(dst, source, digest) {
		return true, nil
	}
	if IsManagedGlobalSkill(name) {
		embedded, _ := EmbeddedSkillFiles(name)
		return possibleLegacyInstall(dst, source, embeddedSkillDigest(embedded)), nil
	}
	return false, nil
}
