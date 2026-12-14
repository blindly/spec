package skills

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// TrackedGenerated returns repo-relative paths that are tracked in Git but
// live under a generated skill target. Generated targets are install output;
// sourceDir (slash, repo-relative, e.g. ".spec/skills") is repo-owned source
// and is never flagged. runGit is the caller's git runner. Returns nil when
// Git is unavailable or root is not a work tree, so callers can treat nil as
// "nothing to report" rather than an error.
func TrackedGenerated(runGit func(args ...string) ([]byte, error), sourceDir string, targets []string) []string {
	if _, err := runGit("rev-parse", "--is-inside-work-tree"); err != nil {
		return nil
	}
	// Map each in-repo generated target dir (slash, root-relative) to itself;
	// skip absolute/out-of-repo targets and anything that resolves to the
	// repo-owned source dir.
	prefixes := map[string]bool{}
	sourceDir = filepath.ToSlash(filepath.Clean(sourceDir))
	for _, t := range targets {
		if filepath.IsAbs(t) {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(t))
		if clean == "." || clean == sourceDir || strings.HasPrefix(clean, sourceDir+"/") {
			continue
		}
		prefixes[clean+"/"] = true
	}
	if len(prefixes) == 0 {
		return nil
	}
	out, err := runGit("ls-files", "-z")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var found []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" {
			continue
		}
		for prefix := range prefixes {
			if strings.HasPrefix(p, prefix) {
				if !seen[p] {
					seen[p] = true
					found = append(found, p)
				}
				break
			}
		}
	}
	sort.Strings(found)
	return found
}

// ReportTrackedGenerated prints advisory migration guidance for tracked
// generated installs, grouping by target dir. Returns the count of tracked
// files (0 means nothing to report).
func ReportTrackedGenerated(out io.Writer, runGit func(args ...string) ([]byte, error), sourceDir string, targets []string) int {
	files := TrackedGenerated(runGit, sourceDir, targets)
	if len(files) == 0 {
		return 0
	}
	byTarget := map[string][]string{}
	for _, f := range files {
		for _, t := range targets {
			if filepath.IsAbs(t) {
				continue
			}
			prefix := filepath.ToSlash(filepath.Clean(t)) + "/"
			if strings.HasPrefix(f, prefix) {
				byTarget[prefix] = append(byTarget[prefix], f)
				break
			}
		}
	}
	for _, prefix := range sortedKeys(byTarget) {
		paths := byTarget[prefix]
		fmt.Fprintf(out, "WARN  %d tracked file(s) under generated skill target %s — install output should not be committed\n", len(paths), strings.TrimSuffix(prefix, "/"))
		fmt.Fprintf(out, "      inspect: spec skill diff <name>; untrack: git rm -r --cached %s; keep %s tracked\n", strings.TrimSuffix(prefix, "/"), filepath.ToSlash(sourceDir))
	}
	return len(files)
}
