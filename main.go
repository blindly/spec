package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

var version = "dev" // overridden by -ldflags "-X main.version=x.y.z"

var commands = map[string]func(args []string, out, errOut io.Writer) error{
	"init":      func(a []string, o, e io.Writer) error { return cmdInitArgs(o, e, a) },
	"bootstrap": func(a []string, o, e io.Writer) error { return cmdBootstrap(o, e) },
	"analyze":   func(a []string, o, e io.Writer) error { return cmdAnalyze(o, e) },
	"validate":  func(a []string, o, e io.Writer) error { return cmdValidate(o, e) },
	"trace":     func(a []string, o, e io.Writer) error { return cmdTrace(o, e) },
	"config": func(a []string, o, e io.Writer) error {
		return cmdConfig(o, e, a)
	},
	"status": func(a []string, o, e io.Writer) error {
		asJSON := false
		for _, arg := range a {
			switch arg {
			case "--json":
				asJSON = true
			default:
				return fmt.Errorf("unknown flag %s", arg)
			}
		}
		return statusReport(o, e, asJSON)
	},
	"ps":       func(a []string, o, e io.Writer) error { return cmdPsArgs(o, e, a) },
	"advise":   func(a []string, o, e io.Writer) error { return cmdAdvise(o, e, a) },
	"commit":   func(a []string, o, e io.Writer) error { return cmdCommit(o, e, a) },
	"push":     func(a []string, o, e io.Writer) error { return cmdPush(o, e, a) },
	"release":  func(a []string, o, e io.Writer) error { return cmdRelease(o, e, a) },
	"ls":       func(a []string, o, e io.Writer) error { return cmdList(o, e, a) },
	"list":     func(a []string, o, e io.Writer) error { return cmdList(o, e, a) },
	"inbox":    func(a []string, o, e io.Writer) error { return cmdInbox(os.Stdin, o, e, a) },
	"role":     cmdRole,
	"persona":  cmdPersona,
	"fact":     func(a []string, o, e io.Writer) error { return cmdFact(o, e, a) },
	"remind":   func(a []string, o, e io.Writer) error { return cmdRemind(o, e, a) },
	"check":    func(a []string, o, e io.Writer) error { return cmdCheckArgs(o, e, a) },
	"verify":   cmdVerify,
	"precheck": func(a []string, o, e io.Writer) error { return cmdPrecheck(o, e) },
	"build":    func(a []string, o, e io.Writer) error { return cmdBuild(o, e) },
	"clean": func(a []string, o, e io.Writer) error {
		if len(a) != 0 {
			return fmt.Errorf("usage: spec clean (no arguments)")
		}
		return cmdClean(o, e)
	},
	"deploy":   func(a []string, o, e io.Writer) error { return cmdDeploy(o, e) },
	"audit":    func(a []string, o, e io.Writer) error { return cmdAudit(o, e) },
	"migrate":  func(a []string, o, e io.Writer) error { return cmdMigrate(o, e, a) },
	"describe": func(a []string, o, e io.Writer) error { return cmdDescribe(o, e) },
	"update": func(a []string, o, e io.Writer) error {
		tag := ""
		verbose := false
		for _, arg := range a {
			if arg == "--verbose" || arg == "-v" {
				verbose = true
			} else {
				tag = arg
			}
		}
		return cmdUpdate(o, e, tag, verbose)
	},
	"idea": func(a []string, o, e io.Writer) error {
		if len(a) < 1 {
			return fmt.Errorf("usage: spec idea <title>")
		}
		return cmdNew(o, e, "idea", strings.Join(a, " "))
	},
	"defer":      func(a []string, o, e io.Writer) error { return cmdDefer(o, a) },
	"undefer":    func(a []string, o, e io.Writer) error { return cmdUndefer(o, a) },
	"discard":    func(a []string, o, e io.Writer) error { return cmdDiscard(o, a) },
	"archive":    func(a []string, o, e io.Writer) error { return cmdArchive(o, a) },
	"unarchive":  func(a []string, o, e io.Writer) error { return cmdUnarchive(o, a) },
	"promote":    func(a []string, o, e io.Writer) error { return cmdPromote(o, a) },
	"demote":     func(a []string, o, e io.Writer) error { return cmdDemote(o, a) },
	"accept":     func(a []string, o, e io.Writer) error { return cmdAccept(o, e, a) },
	"done":       func(a []string, o, e io.Writer) error { return cmdDone(o, e, a) },
	"drift":      func(a []string, o, e io.Writer) error { return cmdDrift(os.Stdin, o, e, a) },
	"diff":       func(a []string, o, e io.Writer) error { return cmdDiff(o, a) },
	"review":     func(a []string, o, e io.Writer) error { return cmdReview(os.Stdin, o, e, a) },
	"acceptance": func(a []string, o, e io.Writer) error { return cmdAcceptance(os.Stdin, o, e, a) },
	"covers":     func(a []string, o, e io.Writer) error { return cmdCovers(o, a) },
	"verified":   func(a []string, o, e io.Writer) error { return cmdVerified(o, a) },
	"skill":      func(a []string, o, e io.Writer) error { return cmdSkill(o, e, a) },
	"sync":       func(a []string, o, e io.Writer) error { return cmdSync(o, e, a) },
	"new": func(a []string, o, e io.Writer) error {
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
		return cmdNewWithKind(o, e, positional[0], strings.Join(positional[1:], " "), kind)
	},
	"import":   func(a []string, o, e io.Writer) error { return cmdImport(o, e, a) },
	"imported": func(a []string, o, e io.Writer) error { return cmdImported(o, e, a) },
	"search": func(a []string, o, e io.Writer) error {
		if len(a) < 1 {
			return fmt.Errorf("usage: spec search <query>")
		}
		return cmdSearch(o, e, strings.Join(a, " "))
	},
	"export": func(a []string, o, e io.Writer) error {
		file := ""
		if len(a) > 0 {
			file = a[0]
		}
		return cmdExport(o, e, file)
	},
	"roadmap": func(a []string, o, e io.Writer) error {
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
			return cmdRoadmapJSON(o, file, inventory)
		}
		return cmdRoadmapMode(o, e, file, inventory)
	},
	"flow": func(a []string, o, e io.Writer) error { return cmdFlow(os.Stdin, o, e, a) },
	"apply": func(a []string, o, e io.Writer) error {
		// `spec apply log` shows the apply-run journal (FEAT-104) instead of
		// running anything; it's the debug view, not a resume mechanism.
		if len(a) > 0 && a[0] == "log" {
			return cmdApplyLog(o, a[1:])
		}
		// extract flags manually: Go's flag pkg stops at the first
		// positional arg, so `spec apply ID --force` would lose --force
		var ids []string
		var opts applyOpts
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
		return cmdApply(os.Stdin, o, e, ids, opts)
	},
	"view": cmdView,
	"edit": func(a []string, o, e io.Writer) error {
		if len(a) < 1 {
			return fmt.Errorf("usage: spec edit <id>")
		}
		return cmdEdit(o, e, a[0])
	},
	"refine": func(a []string, o, e io.Writer) error {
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
		return refine(o, e, ids[0], force)
	},
	"draft": func(a []string, o, e io.Writer) error {
		if len(a) < 2 || a[0] != "feature" {
			return fmt.Errorf("usage: spec draft feature <title>")
		}
		return cmdDraftFeature(o, e, strings.Join(a[1:], " "))
	},
	"graph": func(a []string, o, e io.Writer) error {
		fs := flag.NewFlagSet("graph", flag.ContinueOnError)
		fs.SetOutput(e)
		format := fs.String("format", "text", "output format: text, mermaid, dot, json")
		mermaid := fs.Bool("mermaid", false, "emit a mermaid diagram (alias for --format mermaid)")
		var kinds multiFlag
		fs.Var(&kinds, "edges", "edge kinds: deps, covers, reqs, facts, all (repeatable)")
		impact := fs.String("impact", "", "report specs impacted by a file path or spec id")
		if err := fs.Parse(a); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("usage: spec graph [--format text|mermaid|dot|json] [--edges KIND]... [--impact FILE|ID]")
		}
		opts := graphOpts{Format: *format, Kinds: kinds, Impact: *impact}
		if *mermaid {
			opts.Format = "mermaid"
		}
		return cmdGraphOpts(o, e, opts)
	},
	"web": func(a []string, o, e io.Writer) error {
		fs := flag.NewFlagSet("web", flag.ContinueOnError)
		fs.SetOutput(e)
		port := fs.Int("port", 0, "port to listen on (0 = web_port from config)")
		host := fs.String("host", "", "bind address (e.g. 127.0.0.1, 0.0.0.0; empty = web_host from config)")
		if err := fs.Parse(a); err != nil {
			return err
		}
		return cmdWeb(o, e, *host, *port)
	},
}

// run dispatches a command; returns a process exit code.
func run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return 1
	}
	for _, a := range args[1:] {
		if a == "--help" || a == "-h" {
			if doc, ok := commandDocByName[args[0]]; ok {
				fmt.Fprintln(out, doc)
				return 0
			}
			break
		}
	}
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(out, "spec "+version)
		return 0
	case "completion":
		if err := cmdCompletion(out, errOut, args[1:]); err != nil {
			fmt.Fprintln(errOut, "error:", err)
			return 1
		}
		return 0
	case "help", "--help", "-h":
		if len(args) > 1 {
			if doc, ok := commandDocByName[args[1]]; ok {
				fmt.Fprintln(out, doc)
				return 0
			}
			if guide, ok := topicDocByName[args[1]]; ok {
				fmt.Fprintln(out, guide)
				return 0
			}
			fmt.Fprintf(errOut, "spec: unknown command or topic %q (guides: %s)\n\n", args[1], strings.Join(topicNames(), ", "))
			fmt.Fprint(errOut, usage)
			return 1
		}
		fmt.Fprint(out, usage)
		return 0
	case "__complete":
		cmdCompleteKinds(out, args[1:])
		return 0
	case "hook":
		if err := cmdHook(os.Stdin, out, errOut, args[1:]); err != nil {
			fmt.Fprintln(errOut, "error:", err)
			return 1
		}
		return 0
	}
	fn, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(errOut, "spec: unknown command %q\n\n", args[0])
		fmt.Fprint(errOut, usage)
		return 1
	}
	if err := fn(args[1:], out, errOut); err != nil {
		var ec *exitCodeError
		if errors.As(err, &ec) {
			if ec.err != nil {
				fmt.Fprintln(errOut, "error:", ec.err)
			}
			return ec.code
		}
		fmt.Fprintln(errOut, "error:", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
