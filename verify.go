package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

type verifyCheck struct {
	command string
	paths   []string // validated repository-relative globs; nil means unmapped
}

func verifyCommands(checks []verifyCheck) []string {
	commands := make([]string, 0, len(checks))
	for _, check := range checks {
		commands = append(commands, check.command)
	}
	return commands
}

func cmdVerify(args []string, out, errOut io.Writer) error {
	if len(args) > 1 || len(args) == 1 && (args[0] == "" || strings.HasPrefix(args[0], "-") && args[0] != "--changed") {
		return fmt.Errorf("usage: spec verify [<id> | --changed] (choose at most one; see spec verify --help)")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if cfg.verifyErr != nil {
		return cfg.verifyErr
	}

	var inputs []string
	var basis string
	byCoverage := false
	if len(args) == 0 {
		fmt.Fprintln(out, "Verification mode: full")
		fmt.Fprintln(out, "Selection basis: all configured checks")
	} else {
		if args[0] == "--changed" {
			inputs, err = verifyChangedPaths(st.Root)
			if err != nil {
				return err
			}
			basis = "--changed (staged, unstaged, and untracked non-ignored changes)"
		} else {
			s := st.Get(args[0])
			if s == nil {
				return fmt.Errorf("unknown spec %q; see spec ls for available IDs", args[0])
			}
			for _, entry := range s.Field("covers") {
				if entry = unquote(strings.TrimSpace(entry)); strings.TrimSpace(entry) != "" {
					inputs = append(inputs, entry)
				}
			}
			basis = s.ID() + " covers:"
			byCoverage = true
		}
		fmt.Fprintln(out, "Verification mode: targeted")
		fmt.Fprintf(out, "Selection basis: %s (%d path(s) or pattern(s))\n", basis, len(inputs))
	}

	if len(cfg.Verify) == 0 {
		fmt.Fprintln(out, "No verify commands configured (set `verify: [cmd, ...]` in config).")
		return nil
	}
	targeted := len(args) > 0
	var mask []bool
	fallback := ""
	if targeted {
		var mappedMatch bool
		mask, mappedMatch = selectVerifyChecks(cfg.Verify, inputs, byCoverage)
		switch {
		case len(inputs) == 0 && byCoverage:
			fallback = args[0] + " has no covers: paths"
		case len(inputs) == 0:
			fallback = "no changed paths found"
		case !mappedMatch:
			fallback = "no mapped check matches the input paths"
		}
		if fallback != "" {
			fmt.Fprintf(out, "warning: %s; falling back to full verification.\n", fallback)
			mask = nil
		}
	}
	var selected []string
	for i, check := range cfg.Verify {
		if mask == nil || mask[i] {
			fmt.Fprintf(out, "Selected: %s\n", check.command)
			selected = append(selected, check.command)
		} else {
			fmt.Fprintf(out, "Skipped:  %s\n", check.command)
		}
	}
	if !targeted || fallback != "" {
		err := runVerify(st.Root, cfg, out, errOut)
		if fallback != "" {
			fmt.Fprintln(out, "Fallback ran all configured checks.")
		}
		return err
	}
	err = runCommandList(st.Root, cfg, selected, "check", "Selected checks passed.", out, errOut)
	fmt.Fprintln(out, "Full verification is still needed before the final gate (run `spec verify`).")
	return err
}

// runVerify is the full gate used by apply, commit --verify, and done --verify.
func runVerify(root string, cfg Config, out, errOut io.Writer) error {
	if cfg.verifyErr != nil {
		return cfg.verifyErr
	}
	if len(cfg.Verify) == 0 {
		return nil
	}
	return runChecks(root, cfg, verifyCommands(cfg.Verify), out, errOut)
}

func verifyChangedPaths(root string) ([]string, error) {
	g := diffGit{root: root}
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
		raw, err := g.run(source.args...)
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

func selectVerifyChecks(checks []verifyCheck, inputs []string, byCoverage bool) (selected []bool, mappedMatch bool) {
	patterns := make([][]string, 0, len(inputs))
	uncertain := false
	for _, input := range inputs {
		if byCoverage {
			if strings.HasSuffix(input, "/") { // existing covers: directory prefix
				input += "**"
			}
			if validateVerifyPattern(input) != nil {
				// covers: also accepts forms outside our glob subset, e.g.
				// character classes. We cannot rule out an overlap.
				uncertain = true
				break
			}
		}
		patterns = append(patterns, strings.Split(input, "/"))
	}
	selected = make([]bool, len(checks))
	for i, check := range checks {
		if len(check.paths) == 0 {
			selected[i] = true
			continue
		}
		selected[i] = uncertain
		for _, path := range check.paths {
			if selected[i] {
				break
			}
			glob := strings.Split(path, "/")
			for _, pat := range patterns {
				if verifyGlobsOverlap(glob, pat, !byCoverage) {
					selected[i] = true
					break
				}
			}
		}
		mappedMatch = mappedMatch || selected[i]
	}
	return selected, mappedMatch
}

func validateVerifyPattern(pattern string) error {
	if strings.TrimSpace(pattern) == "" || strings.HasPrefix(pattern, "/") || strings.ContainsAny(pattern, "\\\x00") ||
		len(pattern) >= 2 && pattern[1] == ':' && (pattern[0]|32) >= 'a' && (pattern[0]|32) <= 'z' {
		return fmt.Errorf("want a nonempty repository-relative, slash-separated pattern")
	}
	for _, component := range strings.Split(pattern, "/") {
		switch component {
		case "", ".", "..":
			return fmt.Errorf("empty, '.' and '..' path components are not allowed")
		case "**":
		default:
			if strings.Contains(component, "**") || strings.ContainsAny(component, "[]") {
				return fmt.Errorf("use only '*', '?' and a full '**' component as wildcards")
			}
		}
	}
	return nil
}

// Search pairs of positions in the glob automata. At a **, skip it or
// consume one component of the other pattern. If both have **, consuming
// from both makes no progress, so only the skips are needed.
func verifyGlobsOverlap(a, b []string, literalB bool) bool {
	return verifyGlobSearch(len(a), len(b), func(i, j int) (starA, starB, compatible bool) {
		starA = i < len(a) && a[i] == "**"
		starB = j < len(b) && !literalB && b[j] == "**"
		compatible = i < len(a) && j < len(b) && (starA || starB || verifyComponentsOverlap(a[i], b[j], literalB))
		return
	})
}

func verifyComponentsOverlap(a, b string, literalB bool) bool {
	if !strings.ContainsAny(a, "*?") && (literalB || !strings.ContainsAny(b, "*?")) {
		return a == b
	}
	x, y := []rune(a), []rune(b)
	return verifyGlobSearch(len(x), len(y), func(i, j int) (starA, starB, compatible bool) {
		starA = i < len(x) && x[i] == '*'
		starB = j < len(y) && !literalB && y[j] == '*'
		compatible = i < len(x) && j < len(y) && (starA || starB || x[i] == '?' || !literalB && y[j] == '?' || x[i] == y[j])
		return
	})
}

// A star is both an epsilon edge and a consuming self-loop. Other
// tokens consume and advance; compatible reports whether two tokens
// can consume the same symbol (a path component or a character).
func verifyGlobSearch(aLen, bLen int, tokens func(i, j int) (starA, starB, compatible bool)) bool {
	seen := map[[2]int]bool{}
	var visit func(int, int) bool
	visit = func(i, j int) bool {
		if i == aLen && j == bLen {
			return true
		}
		key := [2]int{i, j}
		if seen[key] {
			return false
		}
		seen[key] = true
		if starA, starB, compatible := tokens(i, j); starA || starB {
			return starA && visit(i+1, j) || starB && visit(i, j+1) ||
				compatible && starA != starB && (starA && visit(i, j+1) || starB && visit(i+1, j))
		} else {
			return compatible && visit(i+1, j+1)
		}
	}
	return visit(0, 0)
}
