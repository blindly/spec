package cmdreview

import (
	"fmt"
	"slices"
	"strings"
)

func VerifyChangedPaths(root string) ([]string, error) {
	g := DiffGit{Root: root}
	fail := func(part string, err error) ([]string, error) {
		return nil, fmt.Errorf("spec verify --changed: cannot determine %s: %w; fix the Git worktree or run full `spec verify`", part, err)
	}
	// A staged and unstaged edit can cancel each other out against HEAD.
	// Take separate inventories. Disabling rename detection gives us the old
	// name (deletion) and the new name (addition) without parsing rename pairs.
	head, err := g.head()
	if err != nil {
		return fail("the Git baseline", err)
	}
	diff := []string{"diff", "--name-only", "-z", "--relative", "--no-renames", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none"}
	staged := append(slices.Clone(diff), "--cached")
	if head != "" {
		staged = append(staged, head)
	} // On an unborn branch, --cached compares against an empty tree.
	sources := []struct {
		name string
		args []string
	}{
		{"staged changes", append(staged, "--")},
		{"unstaged changes", append(diff, "--")},
		{"untracked files", []string{"ls-files", "--others", "--exclude-standard", "-z", "--"}},
	}
	paths := map[string]bool{}
	for _, source := range sources {
		raw, err := g.Run(source.args...)
		if err != nil {
			return fail(source.name, err)
		}
		for raw != "" {
			path, rest, ok := strings.Cut(raw, "\x00")
			if !ok || path == "" {
				return fail(source.name, fmt.Errorf("invalid NUL-delimited Git output"))
			}
			paths[path] = true
			raw = rest
		}
	}
	out := make([]string, 0, len(paths))
	for path := range paths {
		out = append(out, path)
	}
	slices.Sort(out)
	return out, nil
}
