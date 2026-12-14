package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	config "github.com/blindly/spec/internal/config"
)

type verifyCheck = config.VerifyCheck

func verifyCommands(checks []verifyCheck) []string {
	return config.VerifyCommands(checks)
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
			fmt.Fprintf(out, "Selected: %s\n", check.Command)
			selected = append(selected, check.Command)
		} else {
			fmt.Fprintf(out, "Skipped:  %s\n", check.Command)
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
	return config.SelectVerifyChecks(checks, inputs, byCoverage)
}

func verifyGlobsOverlap(a, b []string, literalB bool) bool {
	return config.GlobsOverlap(a, b, literalB)
}
