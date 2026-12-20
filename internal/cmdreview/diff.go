package cmdreview

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type diffSelection struct {
	staged bool
	base   string
}

func (s diffSelection) source() string {
	switch {
	case s.base != "":
		return "base"
	case s.staged:
		return "staged"
	default:
		return "working_tree"
	}
}

type diffPath struct {
	path string
	mode string // mode on the selected side; for deletions/rename sources, the old side
	blob string // only used for index or committed content, not working-tree files
	old  bool   // the path exists only on the old side of the comparison
	diffChange
}

type diffChange struct {
	ChangeStatus string `json:"change_status"`
	ChangeRole   string `json:"change_role,omitempty"`
	RelatedPath  string `json:"related_path,omitempty"`
}

// Prefer an explicit conflict, then a rename/copy destination, then a
// source, then an ordinary known status. Keep the first raw record on ties.
func (c diffChange) priority() int {
	switch {
	case c.ChangeStatus == "U":
		return 4
	case c.ChangeRole == "rename-to" || c.ChangeRole == "copy-to":
		return 3
	case c.RelatedPath != "":
		return 2
	case c.ChangeStatus != "?":
		return 1
	default:
		return 0
	}
}

type selectedGitDiff struct {
	paths                  []diffPath
	patch                  string
	hasHead                bool
	added, deleted, binary int
}

// DiffGit runs local inspection commands without optional index writes,
// external diff drivers, or implicit network access in a partial clone.
// Successful stderr (e.g. Git warnings) is not part of machine output.
type DiffGit struct {
	Root         string
	options, env []string
}

func (g DiffGit) Run(args ...string) (string, error) {
	argv := append([]string{"-c", "core.fsmonitor=false"}, g.options...)
	cmd := exec.Command("git", append(argv, args...)...)
	cmd.Dir = g.Root
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
	cmd.Env = append(cmd.Env, g.env...)
	out, err := cmd.Output()
	if err == nil {
		return string(out), nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) != 0 {
		return "", fmt.Errorf("git %s: %s (%w)", args[0], strings.TrimSpace(string(exit.Stderr)), err)
	}
	return "", fmt.Errorf("git %s: %w", args[0], err)
}

func gitExited(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

func (g DiffGit) head() (string, error) {
	head, err := g.Run("rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err == nil {
		return strings.TrimSpace(head), nil
	}
	if gitExited(err, 1) {
		// An unborn branch is valid; a broken or detached HEAD is not.
		if ref, refErr := g.Run("symbolic-ref", "-q", "HEAD"); refErr == nil {
			if _, refErr := g.Run("show-ref", "--verify", "--quiet", strings.TrimSuffix(ref, "\n")); gitExited(refErr, 1) {
				return "", nil
			}
		}
	}
	return "", fmt.Errorf("could not resolve HEAD: %w", err)
}

// Native diff and add can invoke custom clean/process filters when they
// read working-tree content. Disable those commands, even if a driver is
// marked required. Built-in Git text/EOL and binary rules still apply.
func (g *DiffGit) disableFilters() error {
	keys, err := g.Run("config", "--null", "--name-only", "--get-regexp", `^filter\..*\.(clean|smudge|process|required)$`)
	if err != nil && !gitExited(err, 1) {
		return err
	}
	names := strings.Split(strings.TrimSuffix(keys, "\x00"), "\x00")
	slices.Sort(names)
	for _, key := range slices.Compact(names) {
		if key != "" {
			value := ""
			if strings.HasSuffix(key, ".required") {
				value = "false"
			}
			g.options = append(g.options, "-c", key+"="+value)
		}
	}
	return nil
}

// diffScratch creates and owns temporary Git state outside the worktree.
// Using a shared scratch directory lets the split-index and untracked
// paths below compose without writes to the real repository.
type diffScratch struct {
	path string
}

func (s *diffScratch) open(top string) error {
	if s.path != "" {
		return nil
	}
	tmp, err := filepath.Abs(os.TempDir())
	if err != nil {
		return err
	}
	tmp, err = filepath.EvalSymlinks(tmp)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(top, tmp); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("the temporary directory must be outside the git worktree")
	}
	s.path, err = os.MkdirTemp(tmp, "spec-diff-")
	return err
}

func (g DiffGit) gitPath(args ...string) (string, error) {
	p, err := g.Run(append([]string{"rev-parse", "--path-format=absolute"}, args...)...)
	return strings.TrimSuffix(p, "\n"), err
}

func copyDiffFile(src, dst string, optional bool) error {
	info, err := os.Stat(src)
	if optional && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return err
	}
	// Preserve the index timestamp for Git's racy-stat checks.
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// Git freshens sharedindex.* timestamps even with optional locks disabled.
// When present, redirect just the per-worktree Git directory and copy its
// index bases. Common objects, refs, and repository config stay readable.
func (g *DiffGit) isolateSplitIndex(s *diffScratch, top, index, head string) error {
	dir, err := g.gitPath("--absolute-git-dir")
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var shared []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "sharedindex.") {
			shared = append(shared, e.Name())
		}
	}
	if len(shared) == 0 {
		return nil
	}
	common, err := g.gitPath("--git-common-dir")
	if err != nil {
		return err
	}
	if err := s.open(top); err != nil {
		return err
	}
	shadow := filepath.Join(s.path, "git")
	if err := os.Mkdir(shadow, 0o700); err != nil {
		return err
	}
	if head == "" {
		head = "ref: refs/heads/spec-diff-unborn"
	}
	if err := os.WriteFile(filepath.Join(shadow, "HEAD"), []byte(head+"\n"), 0o600); err != nil {
		return err
	}
	for _, name := range append(shared, "config.worktree") {
		if err := copyDiffFile(filepath.Join(dir, name), filepath.Join(shadow, name), true); err != nil {
			return err
		}
	}
	g.env = append(g.env, "GIT_DIR="+shadow, "GIT_COMMON_DIR="+common, "GIT_WORK_TREE="+top, "GIT_INDEX_FILE="+index)
	return nil
}

// Include untracked paths in the tracked comparison via intent-to-add
// entries in an isolated index. A staged deletion followed by recreation
// is then one net change (or none), not a deletion plus a new-file patch.
func (g *DiffGit) includeUntracked(s *diffScratch, top, index, objects string) (string, error) {
	others, err := g.Run("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil || others == "" {
		return "", err
	}
	if err := s.open(top); err != nil {
		return "", err
	}
	scratch := s.path
	indexCopy := filepath.Join(scratch, "index")
	if err := copyDiffFile(index, indexCopy, true); err != nil {
		return "", err
	}
	objectDir := filepath.Join(scratch, "objects")
	if err := os.Mkdir(objectDir, 0o700); err != nil {
		return "", err
	}
	g.env = append(g.env, "GIT_INDEX_FILE="+indexCopy, "GIT_OBJECT_DIRECTORY="+objectDir)
	g.options = append(g.options, "-c", "core.splitIndex=false")
	// Intent-to-add writes only the empty blob. Do not let Git freshen an
	// existing copy in the real object database while doing so.
	staging := *g
	staging.env = append(append([]string{}, g.env...), "GIT_ALTERNATE_OBJECT_DIRECTORIES=")
	if _, err := staging.Run("add", "--intent-to-add", "--all", "--no-warn-embedded-repo", "--", "."); err != nil {
		return "", err
	}
	// Git's alternate list accepts C-quoted paths (which may contain the
	// list separator). Keep any existing alternates in the same search path.
	alternates := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(objects) + `"`
	if extra := os.Getenv("GIT_ALTERNATE_OBJECT_DIRECTORIES"); extra != "" {
		alternates += string(os.PathListSeparator) + extra
	}
	g.env = append(g.env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+alternates)
	return others, nil
}

func collectGitDiff(root string, selection diffSelection, patch bool) (d selectedGitDiff, err error) {
	g := DiffGit{Root: root}
	worktree, err := g.Run("rev-parse", "--is-inside-work-tree")
	if err != nil {
		return d, fmt.Errorf("requires a git worktree: %w", err)
	}
	if strings.TrimSpace(worktree) != "true" {
		return d, fmt.Errorf("requires a git worktree")
	}
	head, err := g.head()
	if err != nil {
		return d, err
	}
	d.hasHead = head != ""
	top, err := g.gitPath("--show-toplevel")
	if err != nil {
		return d, err
	}
	index, err := g.gitPath("--git-path", "index")
	if err != nil {
		return d, err
	}
	var scratch diffScratch
	defer func() {
		if scratch.path != "" {
			if cleanup := os.RemoveAll(scratch.path); cleanup != nil {
				err = errors.Join(err, fmt.Errorf("clean up temporary diff files: %w", cleanup))
			}
		}
	}()
	old := head
	var revs []string
	switch selection.source() {
	case "base":
		if !d.hasHead {
			return d, fmt.Errorf("--base requires at least one commit")
		}
		ref, err := g.Run("rev-parse", "--verify", "--end-of-options", selection.base+"^{commit}")
		if err != nil {
			return d, fmt.Errorf("invalid base ref %q: %w", selection.base, err)
		}
		mergeBase, err := g.Run("merge-base", strings.TrimSpace(ref), head)
		if err != nil {
			return d, fmt.Errorf("cannot find a merge base for %q and HEAD: %w", selection.base, err)
		}
		revs = []string{strings.TrimSpace(mergeBase), head}
	case "staged":
		revs = []string{"--cached"}
	default:
		if err := g.disableFilters(); err != nil {
			return d, err
		}
	}
	if selection.base == "" {
		if !d.hasHead {
			// Git recognizes its empty tree without storing it. Ask for its
			// ID rather than assuming the repository uses SHA-1.
			id, err := g.Run("hash-object", "-t", "tree", "--stdin")
			if err != nil {
				return d, err
			}
			old = strings.TrimSpace(id)
		}
		revs = append(revs, old)
	}
	objects, err := g.gitPath("--git-path", "objects")
	if err != nil {
		return d, err
	}
	if err := g.isolateSplitIndex(&scratch, top, index, head); err != nil {
		return d, err
	}
	var untracked string
	if selection.source() == "working_tree" {
		untracked, err = g.includeUntracked(&scratch, top, index, objects)
		if err != nil {
			return d, err
		}
	}
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--relative",
		"--find-renames", "--submodule=short", "--ignore-submodules=dirty", "--ita-invisible-in-index"}
	read := func(flags ...string) (string, error) {
		argv := append(append([]string{}, args...), flags...)
		return g.Run(append(append(argv, revs...), "--")...)
	}
	// Ask one git-diff process for the inventory and patch together. Separate
	// inventory and patch commands can observe different worktree, index, or
	// ref states when a concurrent writer changes the repository between them.
	flags := []string{"--raw", "--no-abbrev", "--numstat", "-z"}
	if patch {
		flags = append(flags, "--patch", "--src-prefix=a/", "--dst-prefix=b/")
	}
	combined, err := read(flags...)
	if err != nil {
		return d, err
	}
	inventory, patchText, err := splitDiffInventoryPatch(combined, patch)
	if err != nil {
		return d, err
	}
	if err := d.readInventory(inventory, untracked); err != nil {
		return d, fmt.Errorf("parse git diff inventory: %w", err)
	}
	d.patch = patchText
	return d, nil
}

// splitDiffInventoryPatch separates the machine-readable inventory from the
// patch in one combined git-diff output stream. With -z, Git terminates the
// final inventory path with NUL and then emits another NUL before patch
// output. Paths themselves cannot contain NUL, so the first double-NUL
// followed by a diff header is unambiguous.
func splitDiffInventoryPatch(output string, wantPatch bool) (inventory, patch string, err error) {
	if !wantPatch || output == "" {
		return output, "", nil
	}
	const separator = "\x00\x00diff --git "
	idx := strings.Index(output, separator)
	if idx < 0 {
		return "", "", fmt.Errorf("parse git diff output: inventory/patch separator missing")
	}
	return output[:idx+1], output[idx+2:], nil
}

// Git --raw -z yields a header, path, and (for renames/copies) destination,
// all NUL-terminated. --numstat -z follows, also with NUL-delimited paths.
func (d *selectedGitDiff) readInventory(raw, untracked string) error {
	others := map[string]bool{}
	for _, path := range strings.Split(untracked, "\x00") {
		if path != "" {
			// ls-files marks an embedded repository with a trailing slash;
			// its raw diff entry is a gitlink without the slash.
			others[strings.TrimSuffix(path, "/")] = true
		}
	}
	paths := map[string]diffPath{}
	put := func(p diffPath) {
		if prev, ok := paths[p.path]; ok {
			change := prev.diffChange
			if p.diffChange.priority() > change.priority() {
				change = p.diffChange
			}
			// Keep the original side-selection rule for spec metadata;
			// the best status need not come from the best available blob.
			if prev.mode != "000000" && (!prev.old || p.old) {
				p = prev
			}
			p.diffChange = change
		}
		paths[p.path] = p
	}
	next := func() string {
		s, rest, found := strings.Cut(raw, "\x00")
		if !found {
			return ""
		}
		raw = rest
		return s
	}
	for raw != "" {
		rec := next()
		if strings.HasPrefix(rec, ":") {
			fields := strings.Fields(rec[1:])
			path := next()
			if len(fields) != 5 || path == "" {
				return fmt.Errorf("invalid raw path record %q", rec)
			}
			status := fields[4][:1]
			old := diffPath{path: path, mode: fields[0], blob: fields[2], old: true}
			new := diffPath{path: path, mode: fields[1], blob: fields[3]}
			switch status {
			case "R", "C":
				new.path = next()
				if new.path == "" {
					return fmt.Errorf("missing destination for %q", path)
				}
				role := "rename"
				if status == "C" {
					role = "copy"
				}
				old.diffChange = diffChange{status, role + "-from", new.path}
				new.diffChange = diffChange{status, role + "-to", old.path}
				put(old)
				put(new)
			case "D":
				old.ChangeStatus = status
				put(old)
			default:
				switch status {
				case "A":
					if others[path] {
						status = "?"
					}
				case "M", "T", "U":
				default:
					status = "?"
				}
				new.ChangeStatus = status
				put(new)
			}
			continue
		}
		stats := strings.SplitN(rec, "\t", 3)
		if len(stats) != 3 {
			return fmt.Errorf("invalid numstat record %q", rec)
		}
		if stats[2] == "" { // rename/copy has an empty marker, then two paths
			if next() == "" || next() == "" {
				return fmt.Errorf("missing path(s) in numstat record %q", rec)
			}
		}
		if stats[0] == "-" && stats[1] == "-" {
			d.binary++
		} else {
			a, ea := strconv.Atoi(stats[0])
			b, eb := strconv.Atoi(stats[1])
			if ea != nil || eb != nil {
				return fmt.Errorf("invalid line counts in %q", rec)
			}
			d.added += a
			d.deleted += b
		}
	}
	for _, p := range paths {
		d.paths = append(d.paths, p)
	}
	sort.Slice(d.paths, func(i, j int) bool { return d.paths[i].path < d.paths[j].path })
	return nil
}

func (g DiffGit) specData(p diffPath, selection diffSelection) ([]byte, error) {
	if !strings.HasPrefix(p.mode, "100") { // not a regular file (e.g. a symlink)
		return nil, nil
	}
	if p.old || selection.source() != "working_tree" {
		data, err := g.Run("cat-file", "blob", p.blob)
		return []byte(data), err
	}
	return os.ReadFile(filepath.Join(g.Root, filepath.FromSlash(p.path)))
}

// Quote paths with control characters so each entry of the human report
// stays on one line. JSON uses the original Git path, not this display form.
func displayDiffPath(path string) string {
	if strings.TrimSpace(path) != path || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return strconv.Quote(path)
	}
	return path
}
