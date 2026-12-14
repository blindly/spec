package main

import (
	gitpkg "github.com/blindly/spec/internal/git"
)

// The drift engine lives in internal/git. Root keeps the historical names
// used throughout the command layer as aliases and thin wrappers.

type gitCommit = gitpkg.Commit
type gitRepo = gitpkg.Repo
type driftInfo = gitpkg.Info
type coverageTier = gitpkg.Tier
type coverageCandidate = gitpkg.Candidate
type gitCache = gitpkg.Cache
type treeSnap = gitpkg.TreeSnap

const (
	sharedFileCoverers = gitpkg.SharedFileCoverers
	tierStrong         = gitpkg.TierStrong
	tierModerate       = gitpkg.TierModerate
	tierWeak           = gitpkg.TierWeak
)

func runGit(root string, args ...string) ([]byte, error) { return gitpkg.Run(root, args...) }

func gitDirtyState(root string) (head string, dirty map[string]bool, ok bool) {
	return gitpkg.DirtyState(root)
}

func coverPathspec(c string) string { return gitpkg.CoverPathspec(c) }

func loadGit(root string) *gitRepo { return gitpkg.Load(root) }

func driftPaths(root string) []string { return gitpkg.Paths(root) }

func loadGitFull(root string) *gitRepo { return gitpkg.LoadFull(root) }

func loadGitDrift(root string) *gitRepo { return gitpkg.LoadDrift(root) }

func loadGitPaths(root string, paths []string) *gitRepo { return gitpkg.LoadPaths(root, paths) }

func specPatchChanges(patch string) map[string]bool { return gitpkg.SpecPatchChanges(patch) }

func addLines(set map[string]bool, out []byte) { gitpkg.AddLines(set, out) }

func coverMatches(pattern, file string) bool { return gitpkg.CoverMatches(pattern, file) }

func coveredBy(covers []string, file string) bool { return gitpkg.CoveredBy(covers, file) }

func isCodeFile(rel string) bool { return gitpkg.IsCodeFile(rel) }

func containsStr(list []string, s string) bool { return gitpkg.ContainsStr(list, s) }

func countCoverers(st Store, file string) int { return gitpkg.CountCoverers(st, file) }

func gitStateKey(root string) string { return gitpkg.StateKey(root) }

func snapshotTree(root string) *treeSnap { return gitpkg.SnapshotTree(root) }

func changedSince(root string, before *treeSnap) []string { return gitpkg.ChangedSince(root, before) }
