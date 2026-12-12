package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Imported-document freshness (FEAT-106). An import records the source path,
// a SHA-256 of the source bytes (source_hash), and a SHA-256 of the body as
// written (imported_body_hash). A tracked import whose source changed warns
// in `spec check` and fails `spec imported check` unless it is frozen as an
// intentional snapshot. Imports without source_hash are left alone.

const (
	metaSource           = "source"
	metaSourceHash       = "source_hash"
	metaSourceFrozen     = "source_frozen"
	metaImportedBodyHash = "imported_body_hash"
)

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// bodyDigest hashes an imported body regardless of the blank-line framing
// parseFrontmatter leaves around it.
func bodyDigest(body string) string {
	return hashBytes([]byte(strings.Trim(body, "\n")))
}

// sourcePathForMeta normalizes a source path for storage: paths inside the
// repository become repository-relative slash paths; others stay absolute.
func sourcePathForMeta(root, file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(abs)
}

// resolveSourcePath resolves a stored source path against the repo root.
func resolveSourcePath(root, source string) string {
	if filepath.IsAbs(source) {
		return filepath.FromSlash(source)
	}
	return filepath.Join(root, filepath.FromSlash(source))
}

// sourceFileHash hashes the current contents of a stored source path.
func sourceFileHash(root, source string) (string, error) {
	data, err := os.ReadFile(resolveSourcePath(root, source))
	if err != nil {
		return "", err
	}
	return hashBytes(data), nil
}

// importedState is the freshness classification of one imported document.
type importedState string

const (
	importedFresh   importedState = "fresh"
	importedStale   importedState = "stale"
	importedMissing importedState = "missing"
	importedFrozen  importedState = "frozen"
)

type importFreshness struct {
	Spec    Spec
	State   importedState
	Tracked bool
	Source  string
	Frozen  bool
	Err     error
}

func isTrackedImport(s Spec) bool {
	return s.Type() == "imported" && strings.TrimSpace(metaGet(s.Meta, metaSourceHash, "")) != ""
}

func isFrozenImport(s Spec) bool {
	v := strings.ToLower(strings.TrimSpace(metaGet(s.Meta, metaSourceFrozen, "")))
	return v == "true" || v == "yes" || v == "1"
}

// evaluateImport classifies an imported spec against its recorded source.
func evaluateImport(st Store, s Spec) importFreshness {
	source := metaGet(s.Meta, metaSource, "")
	res := importFreshness{Spec: s, Source: source, Frozen: isFrozenImport(s), Tracked: isTrackedImport(s)}
	switch {
	case !res.Tracked:
		return res
	case res.Frozen:
		res.State = importedFrozen
		return res
	case source == "":
		res.State = importedMissing
		res.Err = fmt.Errorf("no %s recorded", metaSource)
		return res
	}
	current, err := sourceFileHash(st.Root, source)
	if err != nil {
		res.State = importedMissing
		res.Err = err
		return res
	}
	if current == metaGet(s.Meta, metaSourceHash, "") {
		res.State = importedFresh
	} else {
		res.State = importedStale
	}
	return res
}

// importedFreshnessAll returns the classified state of every imported spec in
// ID order, including untracked imports.
func importedFreshnessAll(st Store) []importFreshness {
	var out []importFreshness
	for _, s := range st.Specs() {
		if s.Type() != "imported" {
			continue
		}
		out = append(out, evaluateImport(st, s))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Spec.ID() < out[j].Spec.ID() })
	return out
}

// refreshImport rewrites an imported spec from its source, preserving its id,
// metadata, and body-local edits unless forced. It returns the new spec path.
func refreshImport(st Store, s Spec, force bool) error {
	source := metaGet(s.Meta, metaSource, "")
	if source == "" {
		return fmt.Errorf("%s has no %s to refresh from", s.ID(), metaSource)
	}
	data, err := os.ReadFile(resolveSourcePath(st.Root, source))
	if err != nil {
		return fmt.Errorf("reading source for %s: %w", s.ID(), err)
	}
	if !force {
		recorded := metaGet(s.Meta, metaImportedBodyHash, "")
		if recorded != "" && bodyDigest(s.Body) != recorded {
			return fmt.Errorf("%s has local edits since import; use --force to replace them", s.ID())
		}
	}
	text := toUTF8(data)
	_, body := parseFrontmatter(text)
	body = strings.Trim(body, "\n")
	meta := copyMeta(s.Meta)
	meta[metaSourceHash] = []string{hashBytes(data)}
	meta[metaImportedBodyHash] = []string{bodyDigest(body)}
	return writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, body)), 0o644)
}

func setImportFrozen(st Store, s Spec, frozen bool) error {
	meta := copyMeta(s.Meta)
	if frozen {
		meta[metaSourceFrozen] = []string{"true"}
	} else {
		delete(meta, metaSourceFrozen)
	}
	return writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, s.Body)), 0o644)
}

// importCheckReport is the shared result used by both the human and JSON
// renderings of `spec imported check`.
func cmdImported(out, errOut io.Writer, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: spec imported check|freeze|unfreeze|refresh ...")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	switch args[0] {
	case "check":
		return cmdImportedCheck(out, st, args[1:])
	case "freeze":
		return cmdImportedFreeze(out, st, args[1:], true)
	case "unfreeze":
		return cmdImportedFreeze(out, st, args[1:], false)
	case "refresh":
		return cmdImportedRefresh(out, st, args[1:])
	default:
		return fmt.Errorf("usage: spec imported check|freeze|unfreeze|refresh ...")
	}
}

func cmdImportedCheck(out io.Writer, st Store, args []string) error {
	asJSON := false
	var ids []string
	for _, a := range args {
		switch {
		case a == "--json":
			asJSON = true
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			ids = append(ids, a)
		}
	}
	want := stringSet(ids)
	states := importedFreshnessAll(st)
	if len(want) > 0 {
		for _, id := range ids {
			if s := st.Get(id); s == nil || s.Type() != "imported" {
				return fmt.Errorf("no imported spec %s", id)
			}
		}
		filtered := states[:0]
		for _, f := range states {
			if want[f.Spec.ID()] {
				filtered = append(filtered, f)
			}
		}
		states = filtered
	}
	if asJSON {
		type entry struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Status  string `json:"status"`
			Path    string `json:"path"`
			Source  string `json:"source"`
			State   string `json:"state"`
			Tracked bool   `json:"tracked"`
			Frozen  bool   `json:"frozen"`
			Error   string `json:"error,omitempty"`
		}
		res := struct {
			Imports []entry `json:"imports"`
		}{Imports: []entry{}}
		for _, f := range states {
			e := entry{
				ID: f.Spec.ID(), Title: f.Spec.Title(), Status: f.Spec.Status(),
				Path: relSlash(st.Root, f.Spec.Path), Source: f.Source,
				State: string(f.State), Tracked: f.Tracked, Frozen: f.Frozen,
			}
			if f.Err != nil {
				e.Error = f.Err.Error()
			}
			res.Imports = append(res.Imports, e)
		}
		return writeJSON(out, res)
	}
	bad := 0
	for _, f := range states {
		detail := ""
		switch {
		case f.State == importedMissing && f.Err != nil:
			detail = " (" + f.Err.Error() + ")"
		case f.State == importedStale:
			detail = " (source changed)"
		case f.State == importedFrozen:
			detail = " (snapshot)"
		case !f.Tracked:
			detail = " (untracked)"
		}
		fmt.Fprintf(out, "%-8s %-8s %s  %s%s\n", f.State, f.Spec.ID(), f.Source, f.Spec.Title(), detail)
		if f.State == importedStale || f.State == importedMissing {
			bad++
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d imported source(s) need attention", bad)
	}
	return nil
}

func cmdImportedFreeze(out io.Writer, st Store, args []string, frozen bool) error {
	verb := "unfreeze"
	if frozen {
		verb = "freeze"
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: spec imported %s <ID>...", verb)
	}
	for _, id := range args {
		s := st.Get(id)
		if s == nil || s.Type() != "imported" {
			return fmt.Errorf("no imported spec %s", id)
		}
		if !isTrackedImport(*s) {
			return fmt.Errorf("%s has no recorded source hash; re-import with 'spec import' first", id)
		}
		if err := setImportFrozen(st, *s, frozen); err != nil {
			return err
		}
		if frozen {
			fmt.Fprintf(out, "Froze %s\n", id)
		} else {
			fmt.Fprintf(out, "Unfroze %s\n", id)
		}
	}
	return nil
}

func cmdImportedRefresh(out io.Writer, st Store, args []string) error {
	force := false
	var ids []string
	for _, a := range args {
		switch {
		case a == "--force":
			force = true
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			ids = append(ids, a)
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec imported refresh [--force] <ID>...")
	}
	for _, id := range ids {
		s := st.Get(id)
		if s == nil || s.Type() != "imported" {
			return fmt.Errorf("no imported spec %s", id)
		}
		if err := refreshImport(st, *s, force); err != nil {
			return err
		}
		fmt.Fprintf(out, "Refreshed %s\n", id)
	}
	return nil
}

// importedCheckWarnings returns `spec check` WARN lines for tracked, unfrozen,
// unarchived imports whose source changed or is missing.
func importedCheckWarnings(st Store) []string {
	var out []string
	for _, f := range importedFreshnessAll(st) {
		if f.Spec.Archived || !f.Tracked || f.Frozen {
			continue
		}
		switch f.State {
		case importedStale:
			out = append(out, fmt.Sprintf("%s: imported source %s changed (spec imported refresh %s, or freeze it)", f.Spec.ID(), f.Source, f.Spec.ID()))
		case importedMissing:
			out = append(out, fmt.Sprintf("%s: imported source %s is missing or unreadable (spec imported refresh %s, or freeze it)", f.Spec.ID(), f.Source, f.Spec.ID()))
		}
	}
	return out
}
