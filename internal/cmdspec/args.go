package cmdspec

import (
	"fmt"
	"io"
	"strings"
)

func CmdIdeaArgs(a []string, o, e io.Writer) error {
	if len(a) < 1 {
		return fmt.Errorf("usage: spec idea <title>")
	}
	return CmdNew(o, e, "idea", strings.Join(a, " "))
}

func CmdNewArgs(a []string, o, e io.Writer) error {
	var positional []string
	kind := ""
	for i := 0; i < len(a); i++ {
		switch {
		case a[i] == "--kind":
			i++
			if i >= len(a) || a[i] == "" {
				return fmt.Errorf("--kind requires bug|refactor|migration|investigation|chore")
			}
			kind = a[i]
		case strings.HasPrefix(a[i], "--kind="):
			kind = strings.TrimPrefix(a[i], "--kind=")
			if kind == "" {
				return fmt.Errorf("--kind requires bug|refactor|migration|investigation|chore")
			}
		case strings.HasPrefix(a[i], "--"):
			return fmt.Errorf("unknown flag %s", a[i])
		default:
			positional = append(positional, a[i])
		}
	}
	if len(positional) < 2 {
		return fmt.Errorf("usage: spec new <project|feature|task|adr|idea> [--kind <kind>] <title>")
	}
	return CmdNewWithKind(o, e, positional[0], strings.Join(positional[1:], " "), kind)
}

func CmdApplyArgs(in io.Reader, a []string, o, e io.Writer) error {
	// `spec apply log` shows the apply-run journal (FEAT-104) instead of
	// running anything; it's the debug view, not a resume mechanism.
	if len(a) > 0 && a[0] == "log" {
		return cmdApplyLog(o, a[1:])
	}
	// extract flags manually: Go's flag pkg stops at the first
	// positional arg, so `spec apply ID --force` would lose --force
	var ids []string
	var opts ApplyOpts
	for _, arg := range a {
		switch arg {
		case "--print", "--dry-run":
			opts.Print = true
		case "--run": // kept for compatibility; running is the default
		case "--force":
			opts.Force = true
		case "--yes", "-y":
			opts.Yes = true
		case "--no-verify":
			opts.NoVerify = true
		case "--no-review":
			opts.NoReview = true
		case "--worktree":
			opts.Worktree = true
		default:
			if strings.HasPrefix(arg, "--") {
				return fmt.Errorf("unknown flag %s", arg)
			}
			ids = append(ids, arg)
		}
	}
	return CmdApply(in, o, e, ids, opts)
}

func CmdEditArgs(a []string, o, e io.Writer) error {
	if len(a) < 1 {
		return fmt.Errorf("usage: spec edit <id>")
	}
	return CmdEdit(o, e, a[0])
}

func CmdRefineArgs(a []string, o, e io.Writer) error {
	var ids []string
	force := false
	for _, arg := range a {
		switch {
		case arg == "--force":
			force = true
		case strings.HasPrefix(arg, "--"):
			return fmt.Errorf("unknown flag %s", arg)
		default:
			ids = append(ids, arg)
		}
	}
	if len(ids) != 1 {
		return fmt.Errorf("usage: spec refine <id> [--force]")
	}
	return Refine(o, e, ids[0], force)
}

func CmdDraftArgs(a []string, o, e io.Writer) error {
	if len(a) < 2 || a[0] != "feature" {
		return fmt.Errorf("usage: spec draft feature <title>")
	}
	return CmdDraftFeature(o, e, strings.Join(a[1:], " "))
}
