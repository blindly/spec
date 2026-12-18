package cmdreport

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

func CmdStatusArgs(a []string, o, e io.Writer) error {
	asJSON := false
	for _, arg := range a {
		switch arg {
		case "--json":
			asJSON = true
		default:
			return fmt.Errorf("unknown flag %s", arg)
		}
	}
	return StatusReport(o, e, asJSON)
}

func CmdSearchArgs(a []string, o, e io.Writer) error {
	if len(a) < 1 {
		return fmt.Errorf("usage: spec search <query>")
	}
	return CmdSearch(o, e, strings.Join(a, " "))
}

func CmdExportArgs(a []string, o, e io.Writer) error {
	file := ""
	if len(a) > 0 {
		file = a[0]
	}
	return CmdExport(o, e, file)
}

func CmdRoadmapArgs(a []string, o, e io.Writer) error {
	file := ""
	inventory := false
	asJSON := false
	for _, arg := range a {
		switch arg {
		case "--inventory":
			inventory = true
		case "--json":
			asJSON = true
		default:
			if strings.HasPrefix(arg, "--") {
				return fmt.Errorf("unknown flag %s", arg)
			}
			if file != "" {
				return fmt.Errorf("usage: spec roadmap [--inventory] [--json] [file.md]")
			}
			file = arg
		}
	}
	if asJSON {
		return CmdRoadmapJSON(o, file, inventory)
	}
	return CmdRoadmapMode(o, e, file, inventory)
}

func CmdGraphArgs(a []string, o, e io.Writer) error {
	fs := flag.NewFlagSet("graph", flag.ContinueOnError)
	fs.SetOutput(e)
	format := fs.String("format", "text", "output format: text, mermaid, dot, json")
	mermaid := fs.Bool("mermaid", false, "emit a mermaid diagram (alias for --format mermaid)")
	var kinds MultiFlag
	fs.Var(&kinds, "edges", "edge kinds: deps, covers, reqs, facts, all (repeatable)")
	impact := fs.String("impact", "", "report specs impacted by a file path or spec id")
	if err := fs.Parse(a); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("usage: spec graph [--format text|mermaid|dot|json] [--edges KIND]... [--impact FILE|ID]")
	}
	opts := GraphOpts{Format: *format, Kinds: kinds, Impact: *impact}
	if *mermaid {
		opts.Format = "mermaid"
	}
	return CmdGraphOpts(o, e, opts)
}
