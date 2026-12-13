package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Drift detection (FEAT-012): a system spec "may be stale" when files it
// covers changed after the spec was last updated or verified.

type gitCommit struct {
	SHA, Date, Subject string
	Files              []string // paths relative to the store root
}

// gitRepo is a snapshot of the history and working tree under a store root.
// Loading it runs a fixed handful of git commands, however many specs or
// commits there are.
type gitRepo struct {
	root    string
	head    string
	full    bool            // inference is enabled; spec-touching commits expand to every file
	commits []gitCommit     // newest first; only files under specs/ or covered by a spec
	dirty   map[string]bool // uncommitted changes (tracked or untracked), relative to root
	// specChange["<sha>:<spec path>"] is true when that commit changed the
	// spec's content, not just its covers: line. dirtySpecChange is the same
	// for uncommitted edits.
	specChange      map[string]bool
	dirtySpecChange map[string]bool
	// inferCommits is spec-touching history with every changed file, used by
	// coverage inference. It is loaded lazily and only when full; loading it
	// over just specs/ keeps it cheap even in large repos.
	inferCommits []gitCommit
	inferLoaded  bool
	// changedSince caches the files changed after a checkpoint SHA; many specs
	// share a checkpoint, so one range diff serves them all.
	changedSince map[string]map[string]bool
	// coverLists and covererMemo back isSharedFile, loaded on first use.
	coverLists  [][]string
	covererMemo map[string]int
}

// sharedFileCoverers is the coverer count at which a file counts as shared
// plumbing: a file that many specs cover (main.go, help.go, …) flags every
// one of them on any change, so drift ignores it as a staleness signal and
// covers --infer/trackCoverage refuse to list it. Specs are expected to
// cover the files specific to them.
const sharedFileCoverers = 5

// countCoverers reports how many specs' covers entries match file.
func countCoverers(st Store, file string) int {
	n := 0
	for _, s := range st.Specs() {
		if s.Type() != "task" && coveredBy(s.Field("covers"), file) {
			n++
		}
	}
	return n
}

// isSharedFile reports whether file is covered by sharedFileCoverers or
// more specs — churn on shared plumbing says nothing about any one spec.
func (g *gitRepo) isSharedFile(file string) bool {
	if g.coverLists == nil {
		g.covererMemo = map[string]int{}
		g.coverLists = [][]string{}
		for _, s := range (Store{Root: g.root}).Specs() {
			if s.Type() != "task" {
				g.coverLists = append(g.coverLists, s.Field("covers"))
			}
		}
	}
	n, ok := g.covererMemo[file]
	if !ok {
		for _, covers := range g.coverLists {
			if coveredBy(covers, file) {
				n++
			}
		}
		g.covererMemo[file] = n
	}
	return n >= sharedFileCoverers
}

// runGit runs git in root. With SPEC_TRACE set, each call's duration is
// printed to stderr, to diagnose slow git on a given machine.
func runGit(root string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	start := time.Now()
	out, err := cmd.Output()
	if os.Getenv("SPEC_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "[git %4dms] %s\n", time.Since(start).Milliseconds(), strings.Join(args, " "))
	}
	return out, err
}

// gitDirtyState returns HEAD and the uncommitted files under root; ok is
// false when root isn't in a git work tree (or git isn't installed).
func gitDirtyState(root string) (head string, dirty map[string]bool, ok bool) {
	if out, err := runGit(root, "rev-parse", "--is-inside-work-tree"); err != nil || strings.TrimSpace(string(out)) != "true" {
		return "", nil, false
	}
	dirty = map[string]bool{}
	if out, err := runGit(root, "rev-parse", "HEAD"); err == nil {
		head = strings.TrimSpace(string(out))
	}
	if head != "" {
		if out, err := runGit(root, "diff", "--name-only", "--relative", "HEAD"); err == nil {
			addLines(dirty, out)
		}
	}
	if out, err := runGit(root, "ls-files", "--others", "--exclude-standard"); err == nil {
		addLines(dirty, out)
	}
	return head, dirty, true
}

// coverPathspec turns a covers: entry into a git pathspec.
func coverPathspec(c string) string {
	if strings.ContainsAny(c, "*?[") && !strings.HasSuffix(c, "/") {
		return ":(glob)" + c
	}
	return c
}

// loadGit reads what drift and the system view need: history limited to
// specs/ and the files specs cover, plus the working tree. Reading the whole
// repo's history instead was ~90% of a /system page load.
func loadGit(root string) *gitRepo {
	return loadGitPaths(root, driftPaths(root))
}

// driftPaths is the pathspec set drift needs: specs/ (to see commits that
// touched a spec) plus every explicitly covered path (to see commits that
// changed covered code without touching a spec).
func driftPaths(root string) []string {
	paths := []string{specDir}
	seen := map[string]bool{}
	for _, s := range (Store{Root: root}).Specs() {
		if s.Type() == "task" {
			continue
		}
		for _, c := range s.Field("covers") {
			if !seen[c] {
				seen[c] = true
				paths = append(paths, coverPathspec(c))
			}
		}
	}
	return paths
}

// loadGitFull enables coverage inference: spec-touching commits are read with
// every changed file when inference first needs them. It is what spec covers
// --infer uses. History selection is identical to loadGit.
func loadGitFull(root string) *gitRepo {
	g := loadGit(root)
	if g != nil {
		g.full = true
	}
	return g
}

// loadGitDrift loads the drift pathspec set like loadGit, and enables inference:
// spec-touching commits are additionally read with every changed file, so an
// uncovered file that traveled with a spec is visible. Commits that touch no
// spec are never expanded, unlike walking the whole repository's history.
func loadGitDrift(root string) *gitRepo {
	g := loadGit(root)
	if g != nil {
		g.full = true
	}
	return g
}

func loadGitPaths(root string, paths []string) *gitRepo {
	head, dirty, ok := gitDirtyState(root)
	if !ok {
		return nil
	}
	g := &gitRepo{root: root, head: head, dirty: dirty, specChange: map[string]bool{}, dirtySpecChange: map[string]bool{}}
	if head == "" {
		return g
	}
	args := []string{"log", "--format=@@@%H%x09%cs%x09%s", "--name-only", "--relative"}
	gitArgs := append(args, "--")
	gitArgs = append(gitArgs, paths...)
	out, err := runGit(root, gitArgs...)
	if err != nil {
		return nil
	}
	for _, block := range strings.Split(string(out), "@@@")[1:] {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		parts := strings.SplitN(lines[0], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		c := gitCommit{SHA: parts[0], Date: parts[1], Subject: parts[2]}
		for _, f := range lines[1:] {
			if f = strings.TrimSpace(f); f != "" {
				c.Files = append(c.Files, f)
			}
		}
		g.commits = append(g.commits, c)
	}
	// one patch log over specs/ tells, for every commit, whether it changed
	// a spec's content or only its covers: line
	if out, err := runGit(root, "log", "-p", "--format=@@@%H", "--relative", "--", specDir); err == nil {
		for _, block := range strings.Split(string(out), "@@@")[1:] {
			sha, patch, _ := strings.Cut(block, "\n")
			for f, changed := range specPatchChanges(patch) {
				g.specChange[strings.TrimSpace(sha)+":"+f] = changed
			}
		}
	}
	if out, err := runGit(root, "diff", "--relative", "HEAD", "--", specDir); err == nil {
		g.dirtySpecChange = specPatchChanges(string(out))
	}
	return g
}

// specPatchChanges reads a unified diff and reports, per file, whether any
// changed line is something other than a covers: line.
func specPatchChanges(patch string) map[string]bool {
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
			if !strings.HasPrefix(strings.TrimSpace(line[1:]), "covers:") {
				out[file] = true
			}
		}
	}
	return out
}

func addLines(set map[string]bool, out []byte) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			set[l] = true
		}
	}
}

func (g *gitRepo) rel(p string) string {
	r, err := filepath.Rel(g.root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// loadInference reads spec-touching commits with every changed file, over
// specs/ alone. Full-diff expansion over specs/ is cheap and is all inference
// needs: a candidate must have landed in a commit that touched the spec.
func (g *gitRepo) loadInference() []gitCommit {
	if g.inferLoaded {
		return g.inferCommits
	}
	g.inferLoaded = true
	out, err := runGit(g.root, "log", "--format=@@@%H%x09%cs%x09%s", "--name-only", "--relative", "--full-diff", "--", specDir)
	if err != nil {
		return nil
	}
	for _, block := range strings.Split(string(out), "@@@")[1:] {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		parts := strings.SplitN(lines[0], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		c := gitCommit{SHA: parts[0], Date: parts[1], Subject: parts[2]}
		for _, f := range lines[1:] {
			if f = strings.TrimSpace(f); f != "" {
				c.Files = append(c.Files, f)
			}
		}
		g.inferCommits = append(g.inferCommits, c)
	}
	return g.inferCommits
}

// coverMatches reports whether a covers entry matches a repo-relative file:
// trailing "/" is a directory, glob characters make it a glob, else exact.
func coverMatches(pattern, file string) bool {
	switch {
	case strings.HasSuffix(pattern, "/"):
		return strings.HasPrefix(file, pattern)
	case strings.ContainsAny(pattern, "*?["):
		ok, _ := path.Match(pattern, file)
		return ok
	}
	return pattern == file
}

func coveredBy(covers []string, file string) bool {
	for _, c := range covers {
		if coverMatches(c, file) {
			return true
		}
	}
	return false
}

// isCodeFile filters out what isn't code a spec describes: specs and config,
// dot-directories, docs, lockfiles, and tests.
func isCodeFile(rel string) bool {
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, specDir+"/") || strings.HasPrefix(rel, configDir+"/") {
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

// driftInfo explains why a spec may be stale.
type driftInfo struct {
	Spec        Spec
	Checkpoint  string      // SHA the spec was last updated/verified at
	Files       []string    // explicitly covered files changed since the checkpoint
	Commits     []gitCommit // commits since the checkpoint touching covered files, newest first
	Uncommitted []string    // covered files with uncommitted changes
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
func (g *gitRepo) contentChanged(sha, rel string) bool {
	changed, ok := g.specChange[sha+":"+rel]
	return !ok || changed
}

// drift returns why s may be stale, or nil if it's in sync (or can't tell:
// no coverage, never committed, or its content is being edited).
func (g *gitRepo) drift(s Spec) *driftInfo {
	covers := s.Field("covers")
	rel := g.rel(s.Path)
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
	verified := metaGet(s.Meta, "verified", "")
	for i, c := range g.commits {
		if verified != "" && strings.HasPrefix(c.SHA, verified) {
			cp = i
			break
		}
		if containsStr(c.Files, rel) && g.contentChanged(c.SHA, rel) {
			cp = i
			break
		}
	}
	if cp < 0 {
		return nil
	}
	d := &driftInfo{Spec: s, Checkpoint: g.commits[cp].SHA}
	seen := map[string]bool{}
	for _, c := range g.commits[:cp] {
		hit := false
		for _, f := range c.Files {
			if coveredBy(covers, f) && !g.isSharedFile(f) {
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
		if coveredBy(covers, f) && !g.isSharedFile(f) {
			d.Uncommitted = append(d.Uncommitted, f)
			if !seen[f] {
				seen[f] = true
				d.Files = append(d.Files, f)
			}
		}
	}
	if g.full {
		d.InferredFiles = g.strongInferred(d)
	}
	if len(d.Files) == 0 && len(d.InferredFiles) == 0 {
		return nil
	}
	// A spec whose explicit files are in sync but which has strong inferred
	// gaps isn't stale; the drift report shows the gap as advice, not drift.
	d.OnlyInferred = len(d.Files) == 0
	return d
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// systemDrift checks every system spec; it returns the possibly-stale ones,
// the ids of system specs with no coverage, and specs that are not stale but
// have an inferred coverage gap worth flagging as advice.
func (g *gitRepo) systemDrift(st Store, cfg Config) (stale, gaps []*driftInfo, uncovered []string) {
	for _, s := range st.Specs() {
		if !inSystem(cfg, s) {
			continue
		}
		if len(s.Field("covers")) == 0 {
			uncovered = append(uncovered, s.ID())
			continue
		}
		if d := g.drift(s); d != nil {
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
type coverageTier int

const (
	tierStrong coverageTier = iota
	tierModerate
	tierWeak
)

func (t coverageTier) name() string {
	switch t {
	case tierStrong:
		return "strong"
	case tierModerate:
		return "moderate"
	}
	return "weak"
}

type coverageCandidate struct {
	Path      string
	Tier      coverageTier
	CoChanges int // spec commits that also touched this file
	Newest    int // index of the most recent such commit, 0 = newest
}

// inferCandidates derives coverage from history, ranked by evidence. For each
// code file that still exists and isn't shared plumbing, it counts how many
// commits that touched the spec also touched the file:
//
//	strong   — co_changes >= 2: the file repeatedly travels with the spec
//	moderate — co_changes == 1 in the newest spec-touching commit
//	weak     — co_changes == 1 in an older spec-touching commit
//
// Ordering is tier, co_changes descending, newest first, then path.
func (g *gitRepo) inferCandidates(s Spec) []coverageCandidate {
	commits := g.commits
	if g.full {
		commits = g.loadInference()
	}
	rel := g.rel(s.Path)
	specNewest := -1
	coChanges := map[string]int{}
	newest := map[string]int{}
	for i, c := range commits { // newest first
		if !containsStr(c.Files, rel) {
			continue
		}
		if specNewest < 0 {
			specNewest = i
		}
		for _, f := range c.Files {
			if f == rel || !isCodeFile(f) || g.isSharedFile(f) {
				continue
			}
			if _, err := os.Stat(filepath.Join(g.root, filepath.FromSlash(f))); err != nil {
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
	out := make([]coverageCandidate, 0, len(coChanges))
	for f, n := range coChanges {
		tier := tierWeak
		switch {
		case n >= 2:
			tier = tierStrong
		case newest[f] == specNewest:
			tier = tierModerate
		}
		out = append(out, coverageCandidate{Path: f, Tier: tier, CoChanges: n, Newest: newest[f]})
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

// inferCovers returns every inferred candidate path in evidence order.
func (g *gitRepo) inferCovers(s Spec) []string {
	cands := g.inferCandidates(s)
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.Path
	}
	return out
}

// strongInferred returns changed files since d's checkpoint that have strong
// co-change evidence but are not explicitly covered. "Changed since the
// checkpoint" comes from one range diff plus the working tree, so this never
// walks the whole history per spec.
func (g *gitRepo) strongInferred(d *driftInfo) []string {
	cands := g.inferCandidates(d.Spec)
	if len(cands) == 0 {
		return nil
	}
	changed := g.filesChangedSince(d.Checkpoint)
	covers := d.Spec.Field("covers")
	var out []string
	for _, c := range cands {
		if c.Tier == tierStrong && changed[c.Path] && !coveredBy(covers, c.Path) {
			out = append(out, c.Path)
		}
	}
	return out
}

// filesChangedSince returns the files changed after checkpoint, including the
// working tree. Results are cached per checkpoint because stale specs commonly
// share one.
func (g *gitRepo) filesChangedSince(checkpoint string) map[string]bool {
	if m, ok := g.changedSince[checkpoint]; ok {
		return m
	}
	m := map[string]bool{}
	if out, err := runGit(g.root, "diff", "--name-only", "--relative", checkpoint+"..HEAD"); err == nil {
		addLines(m, out)
	}
	for f := range g.dirty {
		m[f] = true
	}
	if g.changedSince == nil {
		g.changedSince = map[string]map[string]bool{}
	}
	g.changedSince[checkpoint] = m
	return m
}

// gitCache keeps a loaded gitRepo between web requests and reloads it only
// when the repo changes: a new HEAD, a different set of uncommitted files,
// or an edit to one of them.
type gitCache struct {
	mu   sync.Mutex
	key  string
	repo *gitRepo
}

func (c *gitCache) get(root string) *gitRepo {
	key := gitStateKey(root)
	c.mu.Lock()
	defer c.mu.Unlock()
	if key != "" && key == c.key {
		return c.repo
	}
	c.repo, c.key = loadGit(root), key
	return c.repo
}

// gitStateKey fingerprints HEAD plus the working tree (git status, and the
// size and mtime of each listed file). "" means "don't cache" (no git, or no
// commits yet).
func gitStateKey(root string) string {
	out, err := runGit(root, "rev-parse", "HEAD", "--show-toplevel")
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return ""
	}
	status, err := runGit(root, "status", "--porcelain=v1", "-uall")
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

// treeSnap fingerprints the working tree so spec apply can tell which files
// the agent changed: HEAD plus a content hash of every dirty file.
type treeSnap struct {
	head  string
	files map[string]string
}

func snapshotTree(root string) *treeSnap {
	head, dirty, ok := gitDirtyState(root) // working tree only; no history needed
	if !ok {
		return nil
	}
	s := &treeSnap{head: head, files: map[string]string{}}
	for f := range dirty {
		s.files[f] = fileHash(filepath.Join(root, filepath.FromSlash(f)))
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

// changedSince lists files that differ between before and now: dirty files
// whose content changed, plus anything in commits the agent made.
func changedSince(root string, before *treeSnap) []string {
	after := snapshotTree(root)
	if before == nil || after == nil {
		return nil
	}
	set := map[string]bool{}
	for f, h := range after.files {
		if before.files[f] != h {
			set[f] = true
		}
	}
	for f := range before.files {
		if _, ok := after.files[f]; !ok {
			set[f] = true // was dirty, now clean: committed or reverted
		}
	}
	if before.head != "" && after.head != before.head {
		if out, err := runGit(root, "diff", "--name-only", "--relative", before.head, after.head); err == nil {
			addLines(set, out)
		}
	}
	var out []string
	for f := range set {
		out = append(out, f)
	}
	return out
}
