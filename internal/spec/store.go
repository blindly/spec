package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	// SpecDir is the repository directory holding specs.
	SpecDir = "specs"
	// ConfigDir is the repository directory holding spec configuration.
	ConfigDir = ".spec"
	// ArchiveDirName is the subdirectory of specs/ holding archived specs,
	// laid out like specs/ itself (archive/features/, archive/adr/, …).
	ArchiveDirName = "archive"
)

// Prefixes maps a spec type to its ID prefix.
var Prefixes = map[string]string{
	"project": "PROJ", "feature": "FEAT", "task": "TASK", "adr": "ADR", "imported": "DOC", "idea": "IDEA",
}

// SubstituteFacts, when set, resolves {fact:key} placeholders in new spec
// bodies. The root package installs it because fact loading pulls in
// secrets and global config; nil means no substitution.
var SubstituteFacts func(text, root string) string

// Store is a spec-managed repository rooted at Root.
type Store struct {
	Root string
}

func (st Store) SpecPath() string { return filepath.Join(st.Root, SpecDir) }

// Specs returns every spec in the store, best-effort (I/O errors ignored).
func (st Store) Specs() []Spec {
	specs, _ := st.ReadSpecs(false)
	return specs
}

// readSpecs shares the store's metadata parsing. In strict inspection mode,
// surface I/O errors and read only regular files (never follow a symlink or
// try to read a device/pipe as spec metadata).
func (st Store) ReadSpecs(strict bool) ([]Spec, error) {
	var out []Spec
	root := st.SpecPath()
	ignore := func(err error) error {
		if strict {
			return err
		}
		return nil
	}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if path == root && os.IsNotExist(err) {
				return nil
			}
			return ignore(err)
		}
		if info.IsDir() || !strings.HasSuffix(path, ".md") || strict && !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return ignore(err)
		}
		meta, body := ParseFrontmatter(ToUTF8(data))
		rel, _ := filepath.Rel(root, path)
		archived := strings.HasPrefix(filepath.ToSlash(rel), ArchiveDirName+"/")
		out = append(out, Spec{Path: path, Meta: meta, Body: body, Archived: archived})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out, err
}

// Get returns the spec with the given ID, or nil.
func (st Store) Get(id string) *Spec {
	for _, s := range st.Specs() {
		if s.ID() == id {
			return &s
		}
	}
	return nil
}

func (st Store) NextID(specType string) string {
	prefix := Prefixes[specType]
	highest := 0
	re := regexp.MustCompile(`^` + prefix + `-(\d+)`)
	for _, s := range st.Specs() {
		if m := re.FindStringSubmatch(s.ID()); m != nil {
			var n int
			fmt.Sscanf(m[1], "%d", &n)
			if n > highest {
				highest = n
			}
		}
	}
	return fmt.Sprintf("%s-%03d", prefix, highest+1)
}

// typeDirOf returns the top-level type directory a spec lives in, looking
// through specs/archive/ (specs/archive/features/x.md → "features").
func (st Store) TypeDirOf(s Spec) string {
	rel, _ := filepath.Rel(st.SpecPath(), s.Path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if s.Archived && len(parts) > 1 {
		parts = parts[1:]
	}
	return parts[0]
}

// CopyMeta returns a shallow copy of a frontmatter map.
func CopyMeta(m map[string][]string) map[string][]string {
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// TypeDir is the directory under specs/ that holds specs of a type.
func TypeDir(specType string) string {
	switch specType {
	case "feature":
		return "features"
	case "task":
		return "tasks"
	case "idea":
		return "inbox"
	}
	return specType
}

// ReplaceFile moves tmp over dst atomically; on Windows a rename over an
// existing file fails, so dst is moved aside first and restored on error.
func ReplaceFile(tmp, dst string) error {
	old := dst + ".old"
	os.Remove(old)
	if err := os.Rename(dst, old); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Rename(old, dst) // restore
		return err
	}
	// best-effort cleanup; on Windows a running .exe.old can't be deleted
	os.Remove(old)
	return nil
}

// WriteFileAtomic replaces path with data without ever leaving it truncated:
// data goes to a synced temp file in the same directory, which is then
// renamed over path. On any error the original is untouched and the temp
// file is removed.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, perm)
	}
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return ReplaceFile(tmp, path)
	}
	return os.Rename(tmp, path)
}

// moveSpec rewrites s's frontmatter with meta, then moves the file to dst.
// If the move fails, the original frontmatter is restored.
func moveSpec(s Spec, meta map[string][]string, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%s already exists", dst)
	}
	if err := WriteFileAtomic(s.Path, []byte(DumpFrontmatter(meta, s.Body)), 0o644); err != nil {
		return err
	}
	err := os.MkdirAll(filepath.Dir(dst), 0o755)
	if err == nil {
		err = os.Rename(s.Path, dst)
	}
	if err == nil {
		return nil
	}
	err = fmt.Errorf("moving %s to %s: %w", s.Path, dst, err)
	if rerr := WriteFileAtomic(s.Path, []byte(DumpFrontmatter(s.Meta, s.Body)), 0o644); rerr != nil {
		err = fmt.Errorf("%v; restoring frontmatter also failed: %w", err, rerr)
	}
	return err
}

// Archive moves s to specs/archive/<same relative path> and stamps
// archived: <date>. Unarchive reverses it.
func (st Store) Archive(s Spec) (string, error) {
	if s.Archived {
		return "", fmt.Errorf("%s is already archived", s.ID())
	}
	rel, _ := filepath.Rel(st.SpecPath(), s.Path)
	dst := filepath.Join(st.SpecPath(), ArchiveDirName, rel)
	meta := CopyMeta(s.Meta)
	meta["archived"] = []string{time.Now().Format("2006-01-02")}
	return dst, moveSpec(s, meta, dst)
}

// Unarchive reverses Archive.
func (st Store) Unarchive(s Spec) (string, error) {
	if !s.Archived {
		return "", fmt.Errorf("%s is not archived", s.ID())
	}
	rel, _ := filepath.Rel(filepath.Join(st.SpecPath(), ArchiveDirName), s.Path)
	dst := filepath.Join(st.SpecPath(), rel)
	meta := CopyMeta(s.Meta)
	delete(meta, "archived")
	return dst, moveSpec(s, meta, dst)
}

// Create writes a new spec of specType and returns it.
func (st Store) Create(specType, title, body string, extra map[string][]string) (Spec, error) {
	id := st.NextID(specType)
	dir := filepath.Join(st.SpecPath(), TypeDir(specType))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Spec{}, err
	}
	meta := map[string][]string{
		"id":      {id},
		"title":   {title},
		"type":    {specType},
		"status":  {InitialStatus(specType)},
		"created": {time.Now().Format("2006-01-02")},
	}
	for k, v := range extra {
		meta[k] = v
	}
	if specType == "task" && len(meta["kind"]) == 0 {
		meta["kind"] = []string{"chore"}
	}
	if SubstituteFacts != nil {
		body = SubstituteFacts(body, st.Root)
	}
	path := filepath.Join(dir, id+"-"+Slugify(title)+".md")
	if err := os.WriteFile(path, []byte(DumpFrontmatter(meta, body)), 0o644); err != nil {
		return Spec{}, err
	}
	return Spec{Path: path, Meta: meta, Body: body}, nil
}
