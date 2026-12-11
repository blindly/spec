package main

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
	specDir   = "specs"
	configDir = ".spec"
	// roleFileRel is the repo-relative role path as shown to users; slash
	// separators keep output identical on every platform.
	roleFileRel = configDir + "/role.md"
)

var prefixes = map[string]string{
	"project": "PROJ", "feature": "FEAT", "task": "TASK", "adr": "ADR", "imported": "DOC", "idea": "IDEA",
}

// validTypes are the types users can create with spec new / the web form.
var validTypes = map[string]bool{"project": true, "feature": true, "task": true, "adr": true, "idea": true}

// validTaskKinds classify executable work without changing its lifecycle.
var validTaskKinds = map[string]bool{
	"bug": true, "refactor": true, "migration": true, "investigation": true, "chore": true,
}

// specTypes are the typed objects an idea can be promoted to (and that
// refine may suggest).
var specTypes = map[string]bool{"project": true, "feature": true, "task": true, "adr": true}

type Spec struct {
	Path     string
	Meta     map[string][]string
	Body     string
	Archived bool // file lives under specs/archive/ (set by Store.Specs)
}

// archiveDirName is the subdirectory of specs/ holding archived specs, laid
// out like specs/ itself (archive/features/, archive/adr/, …).
const archiveDirName = "archive"

func (s Spec) ID() string {
	return metaGet(s.Meta, "id", strings.TrimSuffix(filepath.Base(s.Path), ".md"))
}
func (s Spec) Title() string { return metaGet(s.Meta, "title", s.ID()) }

// Type returns the frontmatter type, falling back to the parent directory
// name (features→feature, adr→adr, imported→imported, project→project).
func (s Spec) Type() string {
	if t := metaGet(s.Meta, "type", ""); t != "" {
		return t
	}
	switch filepath.Base(filepath.Dir(s.Path)) {
	case "features":
		return "feature"
	case "tasks":
		return "task"
	case "inbox":
		return "idea"
	case "adr", "project", "imported":
		return filepath.Base(filepath.Dir(s.Path))
	}
	return ""
}
func (s Spec) Status() string { return metaGet(s.Meta, "status", initialStatus(s.Type())) }

// IsIdea reports whether s is an untyped inbox idea.
func (s Spec) IsIdea() bool { return s.Type() == "idea" }

func (s Spec) isCompletedTask() bool { return s.Type() == "task" && s.Status() == "implemented" }

// initialStatus is the status a new spec of the given type starts with.
func initialStatus(specType string) string {
	if specType == "idea" {
		return "new"
	}
	return "draft"
}
func (s Spec) Field(k string) []string {
	if s.Meta[k] == nil {
		return nil
	}
	return s.Meta[k]
}

// replaceFile moves tmp over dst atomically; on Windows a rename over an
// existing file fails, so dst is moved aside first and restored on error.
func replaceFile(tmp, dst string) error {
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

// writeFileAtomic replaces path with data without ever leaving it truncated:
// data goes to a synced temp file in the same directory, which is then
// renamed over path. On any error the original is untouched and the temp
// file is removed.
func writeFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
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
		return replaceFile(tmp, path)
	}
	return os.Rename(tmp, path)
}

func (s Spec) Sections() []string {
	var out []string
	var fence markdownFence
	for _, line := range strings.Split(s.Body, "\n") {
		if !fence.contains(line) && strings.HasPrefix(line, "## ") {
			out = append(out, strings.TrimSpace(line[3:]))
		}
	}
	return out
}

// markdownFence tracks the opening delimiter while scanning Markdown lines.
type markdownFence string

// contains reports whether the line is a fence delimiter or fenced content.
func (f *markdownFence) contains(line string) bool {
	line = strings.TrimSpace(line)
	if *f != "" {
		if strings.HasPrefix(line, string(*f)) && strings.Trim(line, string((*f)[0])) == "" {
			*f = ""
		}
		return true
	}
	if !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
		return false
	}
	delimiter := string(line[0])
	info := strings.TrimLeft(line, delimiter)
	if delimiter == "`" && strings.Contains(info, delimiter) {
		return false
	}
	*f = markdownFence(line[:len(line)-len(info)])
	return true
}

var nonAlphanum = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(title string) string {
	slug := strings.Trim(nonAlphanum.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if slug == "" {
		return "untitled"
	}
	return slug
}

// findRoot walks upward from dir looking for a .spec directory.
func findRoot(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, configDir)); err == nil && st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("not in a spec-managed repository (run `spec init`)")
		}
		dir = parent
	}
}

type Store struct {
	Root string
}

func (st Store) specPath() string { return filepath.Join(st.Root, specDir) }

func (st Store) Specs() []Spec {
	specs, _ := st.readSpecs(false)
	return specs
}

// readSpecs shares the store's metadata parsing. In strict inspection mode,
// surface I/O errors and read only regular files (never follow a symlink or
// try to read a device/pipe as spec metadata).
func (st Store) readSpecs(strict bool) ([]Spec, error) {
	var out []Spec
	root := st.specPath()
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
		meta, body := parseFrontmatter(toUTF8(data))
		rel, _ := filepath.Rel(root, path)
		archived := strings.HasPrefix(filepath.ToSlash(rel), archiveDirName+"/")
		out = append(out, Spec{Path: path, Meta: meta, Body: body, Archived: archived})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out, err
}

func (st Store) Get(id string) *Spec {
	for _, s := range st.Specs() {
		if s.ID() == id {
			return &s
		}
	}
	return nil
}

func (st Store) nextID(specType string) string {
	prefix := prefixes[specType]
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
func (st Store) typeDirOf(s Spec) string {
	rel, _ := filepath.Rel(st.specPath(), s.Path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if s.Archived && len(parts) > 1 {
		parts = parts[1:]
	}
	return parts[0]
}

// moveSpec rewrites s's frontmatter with meta, then moves the file to dst.
// If the move fails, the original frontmatter is restored.
func moveSpec(s Spec, meta map[string][]string, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%s already exists", dst)
	}
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, s.Body)), 0o644); err != nil {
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
	if rerr := writeFileAtomic(s.Path, []byte(dumpFrontmatter(s.Meta, s.Body)), 0o644); rerr != nil {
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
	rel, _ := filepath.Rel(st.specPath(), s.Path)
	dst := filepath.Join(st.specPath(), archiveDirName, rel)
	meta := copyMeta(s.Meta)
	meta["archived"] = []string{time.Now().Format("2006-01-02")}
	return dst, moveSpec(s, meta, dst)
}

func (st Store) Unarchive(s Spec) (string, error) {
	if !s.Archived {
		return "", fmt.Errorf("%s is not archived", s.ID())
	}
	rel, _ := filepath.Rel(filepath.Join(st.specPath(), archiveDirName), s.Path)
	dst := filepath.Join(st.specPath(), rel)
	meta := copyMeta(s.Meta)
	delete(meta, "archived")
	return dst, moveSpec(s, meta, dst)
}

func copyMeta(m map[string][]string) map[string][]string {
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// typeDir is the directory under specs/ that holds specs of a type.
func typeDir(specType string) string {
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

func (st Store) Create(specType, title, body string, extra map[string][]string) (Spec, error) {
	id := st.nextID(specType)
	dir := filepath.Join(st.specPath(), typeDir(specType))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Spec{}, err
	}
	meta := map[string][]string{
		"id":      {id},
		"title":   {title},
		"type":    {specType},
		"status":  {initialStatus(specType)},
		"created": {time.Now().Format("2006-01-02")},
	}
	for k, v := range extra {
		meta[k] = v
	}
	if specType == "task" && len(meta["kind"]) == 0 {
		meta["kind"] = []string{"chore"}
	}
	body = substituteFacts(body, st.Root)
	path := filepath.Join(dir, id+"-"+slugify(title)+".md")
	if err := os.WriteFile(path, []byte(dumpFrontmatter(meta, body)), 0o644); err != nil {
		return Spec{}, err
	}
	return Spec{Path: path, Meta: meta, Body: body}, nil
}
