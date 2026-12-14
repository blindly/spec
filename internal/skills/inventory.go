package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// InventoryFormat is the supported skill-ownership metadata format.
const InventoryFormat = 1

// Inventory records managed operational sources and installed skill copies.
type Inventory struct {
	Format   int                     `json:"format"`
	Sources  map[string]ManagedProof `json:"operational_sources"`
	Installs map[string]InstallProof `json:"installs"` // keyed by absolute destination
}

// ManagedProof identifies one managed operational source payload.
type ManagedProof struct {
	Stamp  string `json:"stamp"`
	Digest string `json:"digest"`
}

// InstallProof identifies an installed skill copy or link.
type InstallProof struct {
	Name     string `json:"name"`
	Scope    string `json:"scope"`
	Form     string `json:"form"`
	Identity string `json:"identity"` // exact link text or copy tree hash
}

// ValidDigest reports whether s is a hex-encoded SHA-256 digest.
func ValidDigest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}

// InspectTree reads a physical skill tree without following internal links or
// opening special files. It includes empty directories and, when modes is set,
// file/directory permissions in the digest.
func InspectTree(dir string, modes bool) (map[string][]byte, string, error) {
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
	return files, HashTree(files, dirs, perms), nil
}

// HashTree digests a skill tree's names, contents, and optional modes.
func HashTree(files map[string][]byte, dirs map[string]bool, modes map[string]fs.FileMode) string {
	h := sha256.New()
	for _, rel := range sortedKeys(dirs) {
		fmt.Fprintf(h, "dir %q %o\n", rel, modes[rel])
	}
	for _, rel := range sortedKeys(files) {
		fmt.Fprintf(h, "file %q %o %x\n", rel, modes[rel], sha256.Sum256(files[rel]))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EmbeddedDigest hashes an embedded skill payload, including its implied directories.
func EmbeddedDigest(files map[string][]byte) string {
	dirs := map[string]bool{".": true}
	for rel := range files {
		for parent := filepath.Dir(rel); parent != "."; parent = filepath.Dir(parent) {
			dirs[filepath.ToSlash(parent)] = true
		}
	}
	return HashTree(files, dirs, nil)
}

// KnownLegacyDigest recognizes the unchanged spec payload shipped immediately
// before FEAT-070. Other differing pre-inventory sources cannot be reliably
// dated or attributed.
func KnownLegacyDigest(name, digest string) bool {
	const preFEAT070Spec = "119d46d7bdc0b528758b94921a300e2964f7145c4ae71f4e0c1d065831b5a7e6"
	return name == "spec" && digest == preFEAT070Spec
}

// PossibleLegacyInstall reports whether dst links to or byte-matches source.
func PossibleLegacyInstall(dst, source string, sourceDigest string) bool {
	if link, err := os.Readlink(dst); err == nil {
		return LinkUsesSource(dst, link, source)
	}
	_, digest, err := InspectTree(dst, false)
	return err == nil && sourceDigest != "" && sourceDigest == digest
}

// AbsoluteSkillLink resolves a relative skill symlink target against dst.
func AbsoluteSkillLink(dst, link string) string {
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(dst), link)
	}
	return filepath.Clean(link)
}

// LinkUsesSource reports whether a skill link points at source, tolerating
// lexical library paths that resolve through aliases.
func LinkUsesSource(dst, link, source string) bool {
	link = AbsoluteSkillLink(dst, link)
	if link == source {
		return true
	}
	parent, err := CanonicalDir(filepath.Dir(link))
	return err == nil && filepath.Join(parent, filepath.Base(link)) == source
}

// MeasureInstall records whether dst is a link or copy and its identity.
func MeasureInstall(dst, name string) (InstallProof, error) {
	proof := InstallProof{Name: name, Scope: "global"}
	info, err := os.Lstat(dst)
	if err != nil {
		return proof, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		proof.Form = "link"
		proof.Identity, err = os.Readlink(dst)
	} else {
		proof.Form = "copy"
		_, proof.Identity, err = InspectTree(dst, true)
	}
	return proof, err
}

// CanonicalDir resolves target aliases, but never follows the skill entry being
// managed. Missing parents are allowed (first sync or repair).
func CanonicalDir(dir string) (string, error) {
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
	resolved, err = CanonicalDir(parent)
	return filepath.Join(resolved, filepath.Base(abs)), err
}

// Contains reports whether dir is inside root.
func Contains(root, dir string) bool { return withinRoot(root, dir) }

// PathsOverlap reports whether either path contains the other.
func PathsOverlap(a, b string) bool {
	return withinRoot(a, b) || withinRoot(b, a)
}

func withinRoot(root, dir string) bool {
	absRoot, _ := filepath.Abs(root)
	absDir, _ := filepath.Abs(dir)
	rel, err := filepath.Rel(absRoot, absDir)
	return err == nil && rel != ".." && !hasParentPrefix(rel)
}

func hasParentPrefix(rel string) bool {
	return len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
