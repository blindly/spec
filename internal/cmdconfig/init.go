package cmdconfig

import (
	"fmt"
	"io"
	"strings"

	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/repo"
)

func CmdInit(out, errOut io.Writer) error {
	return CmdInitArgs(out, errOut, nil)
}

// initOptions controls the preset-aware init path (FEAT-115).
type initOptions struct {
	Preset       string
	IncludeRisky bool
	Force        bool
}

// CmdInitArgs parses `spec init [--preset name] [--include-risky] [--force]`
// and initializes the repository. The no-flag path is identical to plain init.
func CmdInitArgs(out, errOut io.Writer, args []string) error {
	var opts initOptions
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--preset":
			if i+1 >= len(args) {
				root, _ := repo.FindRoot(".")
				return listPresets(out, root)
			}
			if strings.HasPrefix(args[i+1], "-") {
				return fmt.Errorf("--preset needs a name (bare --preset lists presets)")
			}
			i++
			opts.Preset = args[i]
		case strings.HasPrefix(a, "--preset="):
			opts.Preset = strings.TrimPrefix(a, "--preset=")
		case a == "--include-risky":
			opts.IncludeRisky = true
		case a == "--force":
			opts.Force = true
		case a == "-h" || a == "--help":
			return fmt.Errorf("usage: spec init [--preset <name> [--include-risky] [--force]]")
		default:
			return fmt.Errorf("unknown argument %q (usage: spec init [--preset <name>])", a)
		}
	}
	if opts.Preset == "" && (opts.IncludeRisky || opts.Force) {
		return fmt.Errorf("--include-risky and --force apply only with --preset")
	}
	return initRepo(out, errOut, opts)
}

func initRepo(out, errOut io.Writer, opts initOptions) error {
	return cmdskill.Initialize(out, errOut, func() error {
		if opts.Preset != "" {
			return applyInitPreset(out, opts)
		}
		return nil
	})
}
