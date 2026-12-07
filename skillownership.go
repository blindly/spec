package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const skillInventoryFormat = 1

// Use the stamped release version even for builds without release ldflags.
// Two different payloads built from the same stamp cannot be ordered safely.
//
//go:embed VERSION
var skillBuildStamp string

func skillStamp() string {
	if version != "dev" {
		return strings.TrimPrefix(version, "v")
	}
	return strings.TrimSpace(skillBuildStamp)
}

func skillStampParts(stamp string) []string {
	m := versionRe.FindStringSubmatch(stamp)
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
		if a, b := atoi(x[i]), atoi(y[i]); a != b {
			return a < b
		}
	}
	return false
}

type skillInventory struct {
	Format   int                          `json:"format"`
	Sources  map[string]managedSkillProof `json:"operational_sources"`
	Installs map[string]skillInstallProof `json:"installs"` // keyed by absolute destination
}

type managedSkillProof struct {
	Stamp  string `json:"stamp"`
	Digest string `json:"digest"`
}

type skillInstallProof struct {
	Name     string `json:"name"`
	Scope    string `json:"scope"`
	Form     string `json:"form"`
	Identity string `json:"identity"` // exact link text or copy tree hash
}

func skillInventoryPath() string {
	return filepath.Join(filepath.Dir(skillLibraryDir()), "skill-ownership.json")
}

func validSkillDigest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}

func loadSkillInventory() (inv skillInventory, raw []byte, err error) {
	p := skillInventoryPath()
	if skillLibraryDir() == "" {
		return inv, nil, fmt.Errorf("no global skill library configured; skipping global skill work")
	}
	info, err := os.Lstat(p)
	if os.IsNotExist(err) {
		return skillInventory{skillInventoryFormat, map[string]managedSkillProof{}, map[string]skillInstallProof{}}, nil, nil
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
		if !personaNamePattern.MatchString(name) || !validSkillDigest(src.Digest) || skillStampParts(src.Stamp) == nil {
			return invalid(fmt.Sprintf("invalid operational source %q", name))
		}
	}
	for dst, install := range inv.Installs {
		if !filepath.IsAbs(dst) || filepath.Clean(dst) != dst || filepath.Base(dst) != install.Name ||
			!personaNamePattern.MatchString(install.Name) || install.Scope != "global" ||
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

func (inv skillInventory) save(previous []byte) error {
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
	return writeFileAtomic(path, data, 0o600)
}

// Inspect a physical tree without following internal links or opening special
// files. Include empty directories; include modes for installed copies, where
// a permission-only edit is a local change too.
func inspectSkillTree(dir string, modes bool) (map[string][]byte, string, error) {
	files := map[string][]byte{}
	dirs := map[string]bool{}
	perms := map[string]fs.FileMode{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return fmt.Errorf("cannot inspect skill tree entry: %w", err)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if modes {
			info, err := d.Info()
			if err != nil {
				return err
			}
			perms[rel] = info.Mode()
		}
		if d.IsDir() {
			dirs[rel] = true
			return nil
		}
		if rel == "." || !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular skill tree entry", path)
		}
		files[rel], err = os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("cannot read skill tree entry: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return files, hashSkillTree(files, dirs, perms), nil
}

func hashSkillTree(files map[string][]byte, dirs map[string]bool, modes map[string]fs.FileMode) string {
	h := sha256.New()
	for _, rel := range sortedKeys(dirs) {
		fmt.Fprintf(h, "dir %q %o\n", rel, modes[rel])
	}
	for _, rel := range sortedKeys(files) {
		fmt.Fprintf(h, "file %q %o %x\n", rel, modes[rel], sha256.Sum256(files[rel]))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func embeddedSkillDigest(files map[string][]byte) string {
	dirs := map[string]bool{".": true}
	for rel := range files {
		for parent := filepath.Dir(rel); parent != "."; parent = filepath.Dir(parent) {
			dirs[filepath.ToSlash(parent)] = true
		}
	}
	return hashSkillTree(files, dirs, nil)
}

// The unchanged spec payload shipped immediately before FEAT-070. Other
// differing pre-inventory sources cannot be reliably dated or attributed.
func knownLegacySkillDigest(name, digest string) bool {
	const preFEAT070Spec = "119d46d7bdc0b528758b94921a300e2964f7145c4ae71f4e0c1d065831b5a7e6"
	return name == "spec" && digest == preFEAT070Spec
}

func possibleLegacyInstall(dst, source string, sourceDigest string) bool {
	if link, err := os.Readlink(dst); err == nil {
		return skillLinkUsesSource(dst, link, source)
	}
	_, digest, err := inspectSkillTree(dst, false)
	return err == nil && sourceDigest != "" && sourceDigest == digest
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

func absoluteSkillLink(dst, link string) string {
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(dst), link)
	}
	return filepath.Clean(link)
}

func skillLinkUsesSource(dst, link, source string) bool {
	link = absoluteSkillLink(dst, link)
	if link == source {
		return true
	}
	// The old installer used the lexical library path; the inventory uses
	// physical target dirs, which may have been configured through aliases.
	parent, err := canonicalSkillDir(filepath.Dir(link))
	return err == nil && filepath.Join(parent, filepath.Base(link)) == source
}

func measureSkillInstall(dst, name string) (skillInstallProof, error) {
	proof := skillInstallProof{Name: name, Scope: "global"}
	info, err := os.Lstat(dst)
	if err != nil {
		return proof, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		proof.Form = "link"
		proof.Identity, err = os.Readlink(dst)
	} else {
		proof.Form = "copy"
		_, proof.Identity, err = inspectSkillTree(dst, true)
	}
	return proof, err
}

// Resolve target aliases, but never follow the skill entry being managed.
// Missing parents are allowed (first sync or repair).
func canonicalSkillDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err == nil {
		return resolved, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	if _, err := os.Lstat(abs); !os.IsNotExist(err) {
		return "", fmt.Errorf("unresolved target directory %s", abs)
	}
	parent := filepath.Dir(abs)
	if parent == abs {
		return "", err
	}
	resolved, err = canonicalSkillDir(parent)
	return filepath.Join(resolved, filepath.Base(abs)), err
}

func skillPathsOverlap(a, b string) bool {
	return withinRoot(a, b) || withinRoot(b, a)
}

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
	return writeSkillFiles(dst, files)
}

func globalSkillFindingsForBlockedInventory(out io.Writer, err error) {
	fmt.Fprintf(out, "FAIL  %v\n", err)
	for _, name := range unionStrings(managedGlobalSkillNames, configFileSkills(globalConfigPath())) {
		if !personaNamePattern.MatchString(name) {
			continue
		}
		fmt.Fprintf(out, "SKIP  %s (skill metadata cannot be interpreted)\n", librarySkillDir(name))
		for _, target := range skillGlobalTargets() {
			fmt.Fprintf(out, "SKIP  %s (skill metadata cannot be interpreted)\n", filepath.Join(target, name))
		}
	}
	fmt.Fprintln(out, "SKIP  global pruning (ownership of other or former targets cannot be determined)")
}

const inspectSkillPath = "; inspect the affected path (left untouched)"
const repairGlobalSkill = "; run 'spec sync --global' with a compatible binary to repair"

// Track current targets, known agent dirs, and arbitrary former targets
// named by the inventory. Only the current target set can request installs.
func collectGlobalSkillPaths(inv skillInventory, globalConfig string, skills []string, onlyRemove string, fail func(string, string)) map[string]map[string]bool {
	active := map[string]bool{}
	known := map[string]bool{}
	addTarget := func(target string, current bool) {
		dir, err := canonicalSkillDir(target)
		if err != nil {
			fail(target, "cannot determine target directory: "+err.Error()+inspectSkillPath)
			return
		}
		if current {
			active[dir] = true
		}
		known[dir] = true
	}
	for _, t := range skillGlobalTargets() {
		addTarget(t, true)
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		for _, t := range mapValues(agentGlobalSkillDirs) {
			addTarget(filepath.Join(home, t), false)
		}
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
	for _, name := range unionStrings(managedGlobalSkillNames, skills) {
		if !personaNamePattern.MatchString(name) {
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
	for _, t := range sortedKeys(known) {
		entries, err := os.ReadDir(t)
		if err != nil && !os.IsNotExist(err) {
			fail(t, "cannot inspect target directory: "+err.Error()+inspectSkillPath)
		}
		for _, e := range entries {
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 || e.Name() == onlyRemove {
				add(e.Name(), filepath.Join(t, e.Name()), false)
			}
		}
	}

	return byName
}

func planManagedSkillSource(name, source, digest string, sourceErr error, prior managedSkillProof, recorded, migrating bool) (files map[string][]byte, refresh, repairPerms bool, blocked string, err error) {
	files, err = embeddedSkillFiles(name)
	if err != nil {
		return
	}
	want := embeddedSkillDigest(files)
	switch {
	case sourceErr != nil && !os.IsNotExist(sourceErr):
		blocked = "unreadable managed source: " + sourceErr.Error() + inspectSkillPath
	case digest != "" && digest != want &&
		!(recorded && digest == prior.Digest && olderSkillStamp(prior.Stamp, skillStamp())) &&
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
	globalConfig := globalConfigPath()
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
	skills := configFileSkills(globalConfig)
	byName := collectGlobalSkillPaths(inv, globalConfig, skills, onlyRemove, fail)

	removals := map[string]skillInstallProof{}
	for _, name := range sortedKeys(byName) {
		paths := byName[name]
		source := filepath.Join(library, name)
		managed := isManagedGlobalSkill(name)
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
		if !personaNamePattern.MatchString(name) {
			for _, dst := range sortedKeys(paths) {
				warn(dst, "unrecognized local entry; preserving")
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
				case !recorded && err == nil && (desired || onlyRemove != "") && raw == nil &&
					legacyGlobalInstall(dst, source, sourceDigest, actual):
					proof = actual // adopt without changing a working install or its form
				default:
					condition := "unknown or unexpected install; ownership cannot be verified"
					if recorded && proof.Form == "copy" && actual.Form == "copy" {
						condition = "stale or locally changed copy; ownership cannot be verified"
					}
					if desired || recorded || onlyRemove != "" {
						fail(dst, condition+inspectSkillPath)
						good = false
					} else {
						warn(dst, "not recorded as managed; preserving local or unknown install")
					}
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
					if err := writeSkillFiles(source, files); err != nil {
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
				inv.Sources[name] = managedSkillProof{skillStamp(), embeddedSkillDigest(files)}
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
		if err := inv.save(raw); err != nil {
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
func cmdSkillGlobal(out, errOut io.Writer, sub, name string, _, quiet bool) error {
	switch sub {
	case "", "check", "sync", "update", "use", "unuse":
	default:
		return fmt.Errorf("usage: spec skill [check|sync|use|unuse <name>] --global")
	}
	config := globalConfigPath()
	skills := configFileSkills(config)
	if sub == "use" || sub == "unuse" {
		if !personaNamePattern.MatchString(name) {
			return fmt.Errorf("usage: spec skill %s <name> --global", sub)
		}
		if isManagedGlobalSkill(name) {
			return fmt.Errorf("the %s skill is managed globally and always enabled", name)
		}
		inv, _, err := loadSkillInventory()
		if err != nil {
			globalSkillFindingsForBlockedInventory(out, err)
			return fmt.Errorf("global skill %s skipped", sub)
		}
		if _, operational := inv.Sources[name]; operational {
			return fmt.Errorf("%s: unrecognized operational skill; use a binary that supports it", librarySkillDir(name))
		}
	}
	if sub == "use" && !contains(skills, name) {
		if !isDir(librarySkillDir(name)) {
			return fmt.Errorf("no library skill %q (see: spec skill library)", name)
		}
		if err := writeGlobalSkillsConfig(config, append(skills, name)); err != nil {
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
	if n > 0 {
		return fmt.Errorf("%d global skill issue(s); see findings above", n)
	}
	if sub == "unuse" {
		if err := writeGlobalSkillsConfig(config, withoutSkill(skills, name)); err != nil {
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
	targets := skillGlobalTargets()
	if home, err := os.UserHomeDir(); err == nil {
		for _, t := range mapValues(agentGlobalSkillDirs) {
			targets = append(targets, filepath.Join(home, t))
		}
	}
	if config := globalConfigPath(); config != "" {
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
		return fmt.Errorf("%s: skipping library-backed skill work: %w", librarySkillDir(name), g.loadErr)
	}
	if proof, recorded := g.inventory.Sources[name]; recorded && (!isManagedGlobalSkill(name) || olderSkillStamp(skillStamp(), proof.Stamp)) {
		return fmt.Errorf("%s: unsupported managed source; use a compatible spec binary", librarySkillDir(name))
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

func repoLegacySkillInstall(st Store, guard repoSkillGuard, dst, name string) (bool, error) {
	if source := repoSkillDir(st.Root, name); isDir(source) {
		abs, _ := filepath.Abs(source)
		_, digest, _ := inspectSkillTree(source, false)
		return possibleLegacyInstall(dst, abs, digest), nil
	}
	if err := guard.libraryAccess(name); err != nil {
		return false, err
	}
	source, _ := filepath.Abs(librarySkillDir(name))
	_, digest, _ := inspectSkillTree(source, false)
	if possibleLegacyInstall(dst, source, digest) {
		return true, nil
	}
	if isManagedGlobalSkill(name) {
		embedded, _ := embeddedSkillFiles(name)
		return possibleLegacyInstall(dst, source, embeddedSkillDigest(embedded)), nil
	}
	return false, nil
}
