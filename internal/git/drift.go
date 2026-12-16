package git

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
)

// SystemSpec reports whether s describes the current system (FEAT-011): an
// implemented feature/project, an accepted ADR, or a still-valid imported doc.
func SystemSpec(cfg config.Config, s spec.Spec) bool {
	if s.Archived {
		return false
	}
	switch s.Type() {
	case "feature", "project":
		return s.Status() == "implemented"
	case "adr":
		return s.Status() == "accepted"
	case "imported":
		return !cfg.IsDone(s.Status())
	}
	return false
}

type Commit struct {
	SHA, Date, Subject string
	Files              []string // paths relative to the store root
}

// Repo is a snapshot of the history and working tree under a store root.
// Loading it runs a fixed handful of git commands, however many specs or
// commits there are.
type Repo struct {
	Root    string
	Head    string
	full    bool            // inference is enabled; spec-touching commits expand to every file
	Commits []Commit        // newest first; only files under specs/ or covered by a spec
	dirty   map[string]bool // uncommitted changes (tracked or untracked), relative to root
	// specChange["<sha>:<spec path>"] is true when that commit changed the
	// spec's content, not just its covers: line. specProse is the stricter
	// variant used for specs covered by other specs: covers: and verified:
	// churn is bookkeeping there too. dirtySpecChange/dirtySpecProse are the
	// same maps for uncommitted edits.
	specChange      map[string]bool
	specProse       map[string]bool
	dirtySpecChange map[string]bool
	dirtySpecProse  map[string]bool
	// inferCommits is spec-touching history with every changed file, used by
	// coverage inference. It is loaded lazily and only when full; loading it
	// over just specs/ keeps it cheap even in large repos.
	inferCommits []Commit
	inferLoaded  bool
	// ChangedSince caches the files changed after a checkpoint SHA; many specs
	// share a checkpoint, so one range diff serves them all.
	ChangedSince map[string]map[string]bool
	// coverLists and covererMemo back isSharedFile, loaded on first use.
	coverLists  [][]string
	covererMemo map[string]int
}

// SharedFileCoverers is the coverer count at which a file counts as shared
// plumbing: a file that many specs cover (main.go, help.go, …) flags every
// one of them on any change, so drift ignores it as a staleness signal and
// covers --infer/trackCoverage refuse to list it. Specs are expected to
// cover the files specific to them.
const SharedFileCoverers = 5

// CountCoverers reports how many specs' covers entries match file.
func CountCoverers(st spec.Store, file string) int {
	n := 0
	for _, s := range st.Specs() {
		if s.Type() != "task" && CoveredBy(s.Field("covers"), file) {
			n++
		}
	}
	return n
}

// isSharedFile reports whether file is covered by SharedFileCoverers or
// more specs — churn on shared plumbing says nothing about any one spec.
func (g *Repo) IsSharedFile(file string) bool {
	if g.coverLists == nil {
		g.covererMemo = map[string]int{}
		g.coverLists = [][]string{}
		for _, s := range (spec.Store{Root: g.Root}).Specs() {
			if s.Type() != "task" {
				g.coverLists = append(g.coverLists, s.Field("covers"))
			}
		}
	}
	n, ok := g.covererMemo[file]
	if !ok {
		for _, covers := range g.coverLists {
			if CoveredBy(covers, file) {
				n++
			}
		}
		g.covererMemo[file] = n
	}
	return n >= SharedFileCoverers
}

// DirtyState returns HEAD and the uncommitted files under root; ok is
// false when root isn't in a git work tree (or git isn't installed).
func DirtyState(root string) (head string, dirty map[string]bool, ok bool) {
	if out, err := Run(root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(string(out)) != "true" {
		return "", nil, false
	}
	dirty = map[string]bool{}
	if out, err := Run(root, "rev-parse", "HEAD"); err == nil {
		head = strings.TrimSpace(string(out))
	}
	if head != "" {
		if out, err := Run(root, "diff", "--name-only", "--relative", "HEAD"); err == nil {
			AddLines(dirty, out)
		}
	}
	if out, err := Run(root, "ls-files", "--others", "--exclude-standard"); err == nil {
		AddLines(dirty, out)
	}
	return head, dirty, true
}

// CoverPathspec turns a covers: entry into a git pathspec.
func CoverPathspec(c string) string {
	if strings.ContainsAny(c, "*?[") && !strings.HasSuffix(c, "/") {
		return ":(glob)" + c
	}
	return c
}

// Load reads what drift and the system view need: history limited to
// specs/ and the files specs cover, plus the working tree. Reading the whole
// repo's history instead was ~90% of a /system page load.
func Load(root string) *Repo {
	return LoadPaths(root, Paths(root))
}

// Paths is the pathspec set drift needs: specs/ (to see commits that
// touched a spec) plus every explicitly covered path (to see commits that
// changed covered code without touching a spec).
func Paths(root string) []string {
	paths := []string{spec.SpecDir}
	seen := map[string]bool{}
	for _, s := range (spec.Store{Root: root}).Specs() {
		if s.Type() == "task" {
			continue
		}
		for _, c := range s.Field("covers") {
			if !seen[c] {
				seen[c] = true
				paths = append(paths, CoverPathspec(c))
			}
		}
	}
	return paths
}

// LoadFull enables coverage inference: spec-touching commits are read with
// every changed file when inference first needs them. It is what spec covers
// --infer uses. History selection is identical to Load.
func LoadFull(root string) *Repo {
	g := Load(root)
	if g != nil {
		g.full = true
	}
	return g
}

// LoadDrift loads the drift pathspec set like Load, and enables inference:
// spec-touching commits are additionally read with every changed file, so an
// uncovered file that traveled with a spec is visible. Commits that touch no
// spec are never expanded, unlike walking the whole repository's history.
func LoadDrift(root string) *Repo {
	g := Load(root)
	if g != nil {
		g.full = true
	}
	return g
}

func LoadPaths(root string, paths []string) *Repo {
	head, dirty, ok := DirtyState(root)
	if !ok {
		return nil
	}
	g := &Repo{Root: root, Head: head, dirty: dirty,
		specChange: map[string]bool{}, specProse: map[string]bool{},
		dirtySpecChange: map[string]bool{}, dirtySpecProse: map[string]bool{}}
	if head == "" {
		return g
	}
	args := []string{"log", "--format=@@@%H%x09%cs%x09%s", "--name-only", "--relative"}
	gitArgs := append(args, "--")
	gitArgs = append(gitArgs, paths...)
	out, err := Run(root, gitArgs...)
	if err != nil {
		return nil
	}
	for _, block := range strings.Split(string(out), "@@@")[1:] {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		parts := strings.SplitN(lines[0], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		c := Commit{SHA: parts[0], Date: parts[1], Subject: parts[2]}
		for _, f := range lines[1:] {
			if f = strings.TrimSpace(f); f != "" {
				c.Files = append(c.Files, f)
			}
		}
		g.Commits = append(g.Commits, c)
	}
	// one patch log over specs/ tells, for every commit, whether it changed
	// a spec's content or only its covers: line
	if out, err := Run(root, "log", "-p", "--format=@@@%H", "--relative", "--", spec.SpecDir); err == nil {
		for _, block := range strings.Split(string(out), "@@@")[1:] {
			sha, patch, _ := strings.Cut(block, "\n")
			for f, changed := range SpecPatchChanges(patch) {
				g.specChange[strings.TrimSpace(sha)+":"+f] = changed
			}
			for f, changed := range SpecProseChanges(patch) {
				g.specProse[strings.TrimSpace(sha)+":"+f] = changed
			}
		}
	}
	if out, err := Run(root, "diff", "--relative", "HEAD", "--", spec.SpecDir); err == nil {
		diff := string(out)
		g.dirtySpecChange = SpecPatchChanges(diff)
		g.dirtySpecProse = SpecProseChanges(diff)
	}
	return g
}

// specChangeExempt lists frontmatter keys whose edits are bookkeeping for a
// spec's own checkpoint: covers: is metadata about the spec, not a change to
// what it says. A verified: stamp still counts — it records a review event.
var specChangeExempt = []string{"covers:"}

// specProseExempt lists bookkeeping keys for specs covered by other specs:
// covers: and verified: churn changes neither what the covered spec says nor
// what covering specs describe, so it must not flag them stale.
var specProseExempt = []string{"covers:", "verified:"}

// SpecPatchChanges reads a unified diff and reports, per file, whether any
// changed line is something other than a covers: line.
func SpecPatchChanges(patch string) map[string]bool {
	return specPatchChanges(patch, specChangeExempt)
}

// SpecProseChanges is SpecPatchChanges with verified: stamp lines also
// exempted — the classification used when one spec covers another's file.
func SpecProseChanges(patch string) map[string]bool {
	return specPatchChanges(patch, specProseExempt)
}

func specPatchChanges(patch string, exempt []string) map[string]bool {
	out := map[string]bool{}
	file := ""
	for _, line := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file = ""
		case strings.HasPrefix(line, "--- a/") && file == "":
			file = line[len("--- a/"):]
			out[file] = out[file] || false
		case strings.HasPrefix(line, "+++ b/"):
			file = line[len("+++ b/"):]
			out[file] = out[file] || false
		case strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "--- "):
		case file != "" && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")):
			if !bookkeepingLine(line, exempt) {
				out[file] = true
			}
		}
	}
	return out
}

func bookkeepingLine(line string, exempt []string) bool {
	body := strings.TrimSpace(line[1:])
	for _, k := range exempt {
		if strings.HasPrefix(body, k) {
			return true
		}
	}
	return false
}

func AddLines(set map[string]bool, out []byte) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			set[l] = true
		}
	}
}

func (g *Repo) Rel(p string) string {
	r, err := filepath.Rel(g.Root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// loadInference reads spec-touching commits with every changed file, over
// specs/ alone. Full-diff expansion over specs/ is cheap and is all inference
// needs: a candidate must have landed in a commit that touched the spec.
func (g *Repo) LoadInference() []Commit {
	if g.inferLoaded {
		return g.inferCommits
	}
	g.inferLoaded = true
	out, err := Run(g.Root, "log", "--format=@@@%H%x09%cs%x09%s", "--name-only", "--relative", "--full-diff", "--", spec.SpecDir)
	if err != nil {
		return nil
	}
	for _, block := range strings.Split(string(out), "@@@")[1:] {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		parts := strings.SplitN(lines[0], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		c := Commit{SHA: parts[0], Date: parts[1], Subject: parts[2]}
		for _, f := range lines[1:] {
			if f = strings.TrimSpace(f); f != "" {
				c.Files = append(c.Files, f)
			}
		}
		g.inferCommits = append(g.inferCommits, c)
	}
	return g.inferCommits
}

// CoverMatches reports whether a covers entry matches a repo-relative file:
// trailing "/" is a directory, glob characters make it a glob, else exact.
func CoverMatches(pattern, file string) bool {
	switch {
	case strings.HasSuffix(pattern, "/"):
		return strings.HasPrefix(file, pattern)
	case strings.ContainsAny(pattern, "*?["):
		ok, _ := path.Match(pattern, file)
		return ok
	}
	return pattern == file
}

func CoveredBy(covers []string, file string) bool {
	for _, c := range covers {
		if CoverMatches(c, file) {
			return true
		}
	}
	return false
}

// IsCodeFile filters out what isn't code a spec describes: specs and config,
// dot-directories, docs, lockfiles, and tests.
func IsCodeFile(rel string) bool {
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, spec.SpecDir+"/") || strings.HasPrefix(rel, spec.ConfigDir+"/") {
		return false
	}
	segs := strings.Split(rel, "/")
	for _, s := range segs[:len(segs)-1] {
		if strings.HasPrefix(s, ".") || s == "test" || s == "tests" || s == "__tests__" {
			return false
		}
	}
	base := segs[len(segs)-1]
	if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "test_") {
		return false
	}
	for _, t := range []string{"_test.", ".test.", ".spec."} {
		if strings.Contains(base, t) {
			return false
		}
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".md", ".markdown", ".rst", ".txt":
		return false
	}
	switch base {
	case "VERSION", "LICENSE", "go.sum", "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "Cargo.lock", "poetry.lock":
		return false
	}
	return true
}

// Info explains why a spec may be stale.
type Info struct {
	Spec        spec.Spec
	Checkpoint  string   // SHA the spec was last updated/verified at
	Files       []string // explicitly covered files changed since the checkpoint
	Commits     []Commit // commits since the checkpoint touching covered files, newest first
	Uncommitted []string // covered files with uncommitted changes
	// InferredFiles are changed files with strong co-change evidence that the
	// spec does not cover explicitly. They are advisory: they never make a
	// spec stale, but they expose a coverage gap.
	InferredFiles []string
	// OnlyInferred is true when nothing explicitly covered changed, but a
	// strong inferred gap did — the spec is not stale, just possibly
	// under-covered.
	OnlyInferred bool
}

// contentChanged reports whether commit sha changed the spec's content, not
// just its covers: line (covers: is bookkeeping about the spec, not a change
// to what it says). Unknown commits count as content changes.
func (g *Repo) ContentChanged(sha, rel string) bool {
	changed, ok := g.specChange[sha+":"+rel]
	return !ok || changed
}

// coveredChange reports whether a commit's touch of a covered file counts as
// staleness evidence: spec files churned only in covers:/verified:
// bookkeeping say nothing about the specs covering them. Unknown commits
// count as changes.
func (g *Repo) coveredChange(sha, f string) bool {
	if !strings.HasPrefix(f, spec.SpecDir+"/") {
		return true
	}
	changed, ok := g.specProse[sha+":"+f]
	return !ok || changed
}

// coveredDirtyChange is coveredChange for uncommitted working-tree files.
func (g *Repo) coveredDirtyChange(f string) bool {
	if !strings.HasPrefix(f, spec.SpecDir+"/") {
		return true
	}
	changed, ok := g.dirtySpecProse[f]
	return !ok || changed
}

// drift returns why s may be stale, or nil if it's in sync (or can't tell:
// no coverage, never committed, or its content is being edited).
func (g *Repo) Drift(s spec.Spec) *Info {
	covers := s.Field("covers")
	rel := g.Rel(s.Path)
	if len(covers) == 0 {
		return nil
	}
	if g.dirty[rel] {
		// untracked (new) spec, or uncommitted edits beyond covers: → being edited
		if changed, tracked := g.dirtySpecChange[rel]; !tracked || changed {
			return nil
		}
	}
	cp := -1
	verified := spec.MetaGet(s.Meta, "verified", "")
	for i, c := range g.Commits {
		if verified != "" && strings.HasPrefix(c.SHA, verified) {
			cp = i
			break
		}
		if slicesContains(c.Files, rel) && g.ContentChanged(c.SHA, rel) {
			cp = i
			break
		}
	}
	if cp < 0 {
		return nil
	}
	d := &Info{Spec: s, Checkpoint: g.Commits[cp].SHA}
	seen := map[string]bool{}
	for _, c := range g.Commits[:cp] {
		hit := false
		for _, f := range c.Files {
			if CoveredBy(covers, f) && !g.IsSharedFile(f) && g.coveredChange(c.SHA, f) {
				hit = true
				if !seen[f] {
					seen[f] = true
					d.Files = append(d.Files, f)
				}
			}
		}
		if hit {
			d.Commits = append(d.Commits, c)
		}
	}
	for f := range g.dirty {
		if CoveredBy(covers, f) && !g.IsSharedFile(f) && g.coveredDirtyChange(f) {
			d.Uncommitted = append(d.Uncommitted, f)
			if !seen[f] {
				seen[f] = true
				d.Files = append(d.Files, f)
			}
		}
	}
	if g.full {
		d.InferredFiles = g.StrongInferred(d)
	}
	if len(d.Files) == 0 && len(d.InferredFiles) == 0 {
		return nil
	}
	// A spec whose explicit files are in sync but which has strong inferred
	// gaps isn't stale; the drift report shows the gap as advice, not drift.
	d.OnlyInferred = len(d.Files) == 0
	return d
}

// ContainsStr reports whether list contains s.
func ContainsStr(list []string, s string) bool { return slicesContains(list, s) }

func slicesContains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// SystemDrift checks every system spec; it returns the possibly-stale ones,
// the ids of system specs with no coverage, and specs that are not stale but
// have an inferred coverage gap worth flagging as advice.
func (g *Repo) SystemDrift(st spec.Store, cfg config.Config) (stale, gaps []*Info, uncovered []string) {
	for _, s := range st.Specs() {
		if !SystemSpec(cfg, s) {
			continue
		}
		if len(s.Field("covers")) == 0 {
			uncovered = append(uncovered, s.ID())
			continue
		}
		if d := g.Drift(s); d != nil {
			if d.OnlyInferred {
				gaps = append(gaps, d)
			} else {
				stale = append(stale, d)
			}
		}
	}
	return stale, gaps, uncovered
}

// Coverage evidence tiers, strongest first. A file that repeatedly travels
// with a spec is a better candidate than one that appeared once.
type Tier int

const (
	TierStrong Tier = iota
	TierModerate
	TierWeak
)

func (t Tier) Name() string {
	switch t {
	case TierStrong:
		return "strong"
	case TierModerate:
		return "moderate"
	}
	return "weak"
}

type Candidate struct {
	Path      string
	Tier      Tier
	CoChanges int // spec commits that also touched this file
	Newest    int // index of the most recent such commit, 0 = newest
}

// InferCandidates derives coverage from history, ranked by evidence. For each
// code file that still exists and isn't shared plumbing, it counts how many
// commits that touched the spec also touched the file:
//
//	strong   — co_changes >= 2: the file repeatedly travels with the spec
//	moderate — co_changes == 1 in the newest spec-touching commit
//	weak     — co_changes == 1 in an older spec-touching commit
//
// Ordering is tier, co_changes descending, newest first, then path.
func (g *Repo) InferCandidates(s spec.Spec) []Candidate {
	commits := g.Commits
	if g.full {
		commits = g.LoadInference()
	}
	rel := g.Rel(s.Path)
	specNewest := -1
	coChanges := map[string]int{}
	newest := map[string]int{}
	for i, c := range commits { // newest first
		if !slicesContains(c.Files, rel) {
			continue
		}
		if specNewest < 0 {
			specNewest = i
		}
		for _, f := range c.Files {
			if f == rel || !IsCodeFile(f) || g.IsSharedFile(f) {
				continue
			}
			if _, err := os.Stat(filepath.Join(g.Root, filepath.FromSlash(f))); err != nil {
				continue
			}
			coChanges[f]++
			if _, ok := newest[f]; !ok {
				newest[f] = i
			}
		}
	}
	if specNewest < 0 {
		return nil
	}
	out := make([]Candidate, 0, len(coChanges))
	for f, n := range coChanges {
		tier := TierWeak
		switch {
		case n >= 2:
			tier = TierStrong
		case newest[f] == specNewest:
			tier = TierModerate
		}
		out = append(out, Candidate{Path: f, Tier: tier, CoChanges: n, Newest: newest[f]})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Tier != b.Tier {
			return a.Tier < b.Tier
		}
		if a.CoChanges != b.CoChanges {
			return a.CoChanges > b.CoChanges
		}
		if a.Newest != b.Newest {
			return a.Newest < b.Newest
		}
		return a.Path < b.Path
	})
	return out
}

// InferCovers returns every inferred candidate path in evidence order.
func (g *Repo) InferCovers(s spec.Spec) []string {
	cands := g.InferCandidates(s)
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.Path
	}
	return out
}

// StrongInferred returns changed files since d's checkpoint that have strong
// co-change evidence but are not explicitly covered. "Changed since the
// checkpoint" comes from one range diff plus the working tree, so this never
// walks the whole history per spec.
func (g *Repo) StrongInferred(d *Info) []string {
	cands := g.InferCandidates(d.Spec)
	if len(cands) == 0 {
		return nil
	}
	changed := g.FilesChangedSince(d.Checkpoint)
	covers := d.Spec.Field("covers")
	var out []string
	for _, c := range cands {
		if c.Tier == TierStrong && changed[c.Path] && !CoveredBy(covers, c.Path) {
			out = append(out, c.Path)
		}
	}
	return out
}

// FilesChangedSince returns the files changed after checkpoint, including the
// working tree. Results are cached per checkpoint because stale specs commonly
// share one.
func (g *Repo) FilesChangedSince(checkpoint string) map[string]bool {
	if m, ok := g.ChangedSince[checkpoint]; ok {
		return m
	}
	m := map[string]bool{}
	if out, err := Run(g.Root, "diff", "--name-only", "--relative", checkpoint+"..HEAD"); err == nil {
		AddLines(m, out)
	}
	for f := range g.dirty {
		m[f] = true
	}
	if g.ChangedSince == nil {
		g.ChangedSince = map[string]map[string]bool{}
	}
	g.ChangedSince[checkpoint] = m
	return m
}

// Cache keeps a loaded Repo between web requests and reloads it only
// when the repo changes: a new HEAD, a different set of uncommitted files,
// or an edit to one of them.
type Cache struct {
	mu   sync.Mutex
	key  string
	repo *Repo
}

func (c *Cache) Get(root string) *Repo {
	key := StateKey(root)
	c.mu.Lock()
	defer c.mu.Unlock()
	if key != "" && key == c.key {
		return c.repo
	}
	c.repo, c.key = Load(root), key
	return c.repo
}

// StateKey fingerprints HEAD plus the working tree (git status, and the
// size and mtime of each listed file). "" means "don't cache" (no git, or no
// commits yet).
func StateKey(root string) string {
	out, err := Run(root, "rev-parse", "HEAD", "--show-toplevel")
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return ""
	}
	status, err := Run(root, "status", "--porcelain=v1", "-uall")
	if err != nil {
		return ""
	}
	h := sha256.New()
	h.Write(out)
	h.Write(status)
	for _, l := range strings.Split(string(status), "\n") {
		if len(l) < 4 {
			continue
		}
		p := l[3:]
		if i := strings.Index(p, " -> "); i >= 0 {
			p = p[i+4:]
		}
		if fi, err := os.Stat(filepath.Join(lines[1], strings.Trim(p, `"`))); err == nil {
			fmt.Fprintf(h, "%s %d %d\n", p, fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TreeSnap fingerprints the working tree so spec apply can tell which files
// the agent changed: HEAD plus a content hash of every dirty file.
type TreeSnap struct {
	Head  string
	Files map[string]string
}

func SnapshotTree(root string) *TreeSnap {
	head, dirty, ok := DirtyState(root) // working tree only; no history needed
	if !ok {
		return nil
	}
	s := &TreeSnap{Head: head, Files: map[string]string{}}
	for f := range dirty {
		s.Files[f] = fileHash(filepath.Join(root, filepath.FromSlash(f)))
	}
	return s
}

func fileHash(p string) string {
	data, err := os.ReadFile(p)
	if err != nil {
		return "missing"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ChangedSince lists files that differ between before and now: dirty files
// whose content changed, plus anything in commits the agent made.
func ChangedSince(root string, before *TreeSnap) []string {
	after := SnapshotTree(root)
	if before == nil || after == nil {
		return nil
	}
	set := map[string]bool{}
	for f, h := range after.Files {
		if before.Files[f] != h {
			set[f] = true
		}
	}
	for f := range before.Files {
		if _, ok := after.Files[f]; !ok {
			set[f] = true // was dirty, now clean: committed or reverted
		}
	}
	if before.Head != "" && after.Head != before.Head {
		if out, err := Run(root, "diff", "--name-only", "--relative", before.Head, after.Head); err == nil {
			AddLines(set, out)
		}
	}
	var out []string
	for f := range set {
		out = append(out, f)
	}
	return out
}
