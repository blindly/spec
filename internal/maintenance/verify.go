package maintenance

import (
	"fmt"
	"io"
	"strings"

	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

func CmdVerify(args []string, out, errOut io.Writer) error {
	if len(args) > 1 || len(args) == 1 && (args[0] == "" || strings.HasPrefix(args[0], "-") && args[0] != "--changed") {
		return fmt.Errorf("usage: spec verify [<id> | --changed] (choose at most one; see spec verify --help)")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if cfg.VerifyErr != nil {
		return cfg.VerifyErr
	}

	var inputs []string
	var basis string
	byCoverage := false
	if len(args) == 0 {
		fmt.Fprintln(out, "Verification mode: full")
		fmt.Fprintln(out, "Selection basis: all configured checks")
	} else {
		if args[0] == "--changed" {
			inputs, err = cmdreview.VerifyChangedPaths(st.Root)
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
				if entry = config.Unquote(strings.TrimSpace(entry)); strings.TrimSpace(entry) != "" {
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
		mask, mappedMatch = config.SelectVerifyChecks(cfg.Verify, inputs, byCoverage)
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
		err := RunVerify(st.Root, cfg, out, errOut)
		if fallback != "" {
			fmt.Fprintln(out, "Fallback ran all configured checks.")
		}
		return err
	}
	err = runCommandList(st.Root, cfg, selected, "check", "Selected checks passed.", out, errOut)
	fmt.Fprintln(out, "Full verification is still needed before the final gate (run `spec verify`).")
	return err
}

// RunVerify is the full gate used by apply, commit --verify, and done --verify.
func RunVerify(root string, cfg config.Config, out, errOut io.Writer) error {
	if cfg.VerifyErr != nil {
		return cfg.VerifyErr
	}
	if len(cfg.Verify) == 0 {
		return nil
	}
	return RunChecks(root, cfg, config.VerifyCommands(cfg.Verify), out, errOut)
}
