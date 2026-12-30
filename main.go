package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/blindly/spec/internal/buildinfo"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/cmdconfig"
	"github.com/blindly/spec/internal/cmddoc"
	"github.com/blindly/spec/internal/cmdgit"
	"github.com/blindly/spec/internal/cmdhelp"
	"github.com/blindly/spec/internal/cmdreport"
	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/cmdupdate"
	"github.com/blindly/spec/internal/cmdweb"
	"github.com/blindly/spec/internal/maintenance"
	"github.com/blindly/spec/internal/repo"
)

var version = "dev" // overridden by -ldflags "-X main.version=x.y.z"

//go:embed VERSION
var buildStamp string

func init() {
	buildinfo.Version = version
	buildinfo.Stamp = buildStamp
}

var commands = map[string]func(args []string, out, errOut io.Writer) error{
	"init":      func(a []string, o, e io.Writer) error { return cmdconfig.CmdInitArgs(o, e, a) },
	"bootstrap": func(a []string, o, e io.Writer) error { return cmdspec.CmdBootstrap(o, e) },
	"analyze":   func(a []string, o, e io.Writer) error { return cmdreport.CmdAnalyze(o, e) },
	"validate":  func(a []string, o, e io.Writer) error { return cmdcheck.CmdValidate(o, e) },
	"trace":     func(a []string, o, e io.Writer) error { return cmdreport.CmdTrace(o, e) },
	"config": func(a []string, o, e io.Writer) error {
		return cmdconfig.CmdConfig(o, e, a)
	},
	"status":     cmdreport.CmdStatusArgs,
	"ps":         func(a []string, o, e io.Writer) error { return cmdreport.CmdPsArgs(o, e, a) },
	"advise":     func(a []string, o, e io.Writer) error { return cmdreport.CmdAdvise(o, e, a) },
	"commit":     func(a []string, o, e io.Writer) error { return cmdgit.CmdCommit(o, e, a) },
	"push":       func(a []string, o, e io.Writer) error { return cmdgit.CmdPush(o, e, a) },
	"release":    func(a []string, o, e io.Writer) error { return cmdgit.CmdRelease(o, e, a) },
	"ls":         func(a []string, o, e io.Writer) error { return cmdreport.CmdList(o, e, a) },
	"list":       func(a []string, o, e io.Writer) error { return cmdreport.CmdList(o, e, a) },
	"inbox":      func(a []string, o, e io.Writer) error { return cmdspec.CmdInbox(os.Stdin, o, e, a) },
	"role":       repo.CmdRole,
	"persona":    repo.CmdPersona,
	"fact":       func(a []string, o, e io.Writer) error { return repo.CmdFact(o, e, a) },
	"remind":     func(a []string, o, e io.Writer) error { return repo.CmdRemind(o, e, a) },
	"check":      func(a []string, o, e io.Writer) error { return cmdcheck.CmdCheckArgs(o, e, a) },
	"verify":     maintenance.CmdVerify,
	"precheck":   func(a []string, o, e io.Writer) error { return maintenance.CmdPrecheck(o, e) },
	"build":      func(a []string, o, e io.Writer) error { return maintenance.CmdBuild(o, e) },
	"clean":      maintenance.CmdCleanArgs,
	"deploy":     func(a []string, o, e io.Writer) error { return maintenance.CmdDeploy(o, e) },
	"audit":      func(a []string, o, e io.Writer) error { return maintenance.CmdAudit(o, e) },
	"probe":      runProbe,
	"tui":        func(a []string, o, e io.Writer) error { return maintenance.CmdTui(a, os.Stdin, o, e) },
	"migrate":    func(a []string, o, e io.Writer) error { return cmdconfig.CmdMigrate(o, e, a) },
	"describe":   func(a []string, o, e io.Writer) error { return cmdconfig.CmdDescribe(o, e) },
	"update":     cmdupdate.CmdUpdateArgs,
	"idea":       cmdspec.CmdIdeaArgs,
	"defer":      func(a []string, o, e io.Writer) error { return cmdspec.CmdDefer(o, a) },
	"undefer":    func(a []string, o, e io.Writer) error { return cmdspec.CmdUndefer(o, a) },
	"discard":    func(a []string, o, e io.Writer) error { return cmdspec.CmdDiscard(o, a) },
	"archive":    func(a []string, o, e io.Writer) error { return cmdspec.CmdArchive(o, a) },
	"unarchive":  func(a []string, o, e io.Writer) error { return cmdspec.CmdUnarchive(o, a) },
	"promote":    func(a []string, o, e io.Writer) error { return cmdspec.CmdPromote(o, a) },
	"demote":     func(a []string, o, e io.Writer) error { return cmdspec.CmdDemote(o, a) },
	"accept":     func(a []string, o, e io.Writer) error { return cmdspec.CmdAccept(o, e, a) },
	"done":       func(a []string, o, e io.Writer) error { return cmdspec.CmdDone(o, e, a) },
	"drift":      func(a []string, o, e io.Writer) error { return cmdreview.CmdDrift(os.Stdin, o, e, a) },
	"diff":       func(a []string, o, e io.Writer) error { return cmdreview.CmdDiff(o, a) },
	"review":     func(a []string, o, e io.Writer) error { return cmdreview.CmdReview(os.Stdin, o, e, a) },
	"acceptance": func(a []string, o, e io.Writer) error { return cmdreview.CmdAcceptance(os.Stdin, o, e, a) },
	"covers":     func(a []string, o, e io.Writer) error { return cmdreview.CmdCovers(o, a) },
	"verified":   func(a []string, o, e io.Writer) error { return cmdreview.CmdVerified(o, a) },
	"skill":      func(a []string, o, e io.Writer) error { return cmdskill.CmdSkill(o, e, a) },
	"sync":       func(a []string, o, e io.Writer) error { return cmdskill.CmdSync(o, e, a) },
	"new":        cmdspec.CmdNewArgs,
	"import":     func(a []string, o, e io.Writer) error { return cmdcheck.CmdImport(o, e, a) },
	"imported":   func(a []string, o, e io.Writer) error { return cmdcheck.CmdImported(o, e, a) },
	"search":     cmdreport.CmdSearchArgs,
	"export":     cmdreport.CmdExportArgs,
	"roadmap":    cmdreport.CmdRoadmapArgs,
	"flow":       func(a []string, o, e io.Writer) error { return cmdspec.CmdFlow(os.Stdin, o, e, a) },
	"apply":      func(a []string, o, e io.Writer) error { return cmdspec.CmdApplyArgs(os.Stdin, a, o, e) },
	"view":       cmdweb.CmdView,
	"edit":       cmdspec.CmdEditArgs,
	"refine":     cmdspec.CmdRefineArgs,
	"draft":      cmdspec.CmdDraftArgs,
	"graph":      cmdreport.CmdGraphArgs,
	"web":        cmdweb.CmdWebArgs,
}

func runProbe(a []string, o, e io.Writer) error {
	if len(a) != 0 {
		return fmt.Errorf("usage: spec probe (no arguments)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return maintenance.CmdProbe(ctx, o, e)
}

// Run dispatches a command; returns a process exit code.
func run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, cmddoc.Usage)
		return 1
	}
	for _, a := range args[1:] {
		if a == "--help" || a == "-h" {
			if doc, ok := cmddoc.CommandDocByName[args[0]]; ok {
				fmt.Fprintln(out, doc)
				return 0
			}
			break
		}
	}
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(out, "spec "+buildinfo.Version)
		return 0
	case "completion":
		if err := cmdhelp.CmdCompletion(out, errOut, args[1:]); err != nil {
			fmt.Fprintln(errOut, "error:", err)
			return 1
		}
		return 0
	case "help", "--help", "-h":
		if len(args) > 1 {
			if doc, ok := cmddoc.CommandDocByName[args[1]]; ok {
				fmt.Fprintln(out, doc)
				return 0
			}
			if guide, ok := cmddoc.TopicDocByName[args[1]]; ok {
				fmt.Fprintln(out, guide)
				return 0
			}
			fmt.Fprintf(errOut, "spec: unknown command or topic %q (guides: %s)\n\n", args[1], strings.Join(cmddoc.TopicNames(), ", "))
			fmt.Fprint(errOut, cmddoc.Usage)
			return 1
		}
		fmt.Fprint(out, cmddoc.Usage)
		return 0
	case "__complete":
		cmdhelp.CmdCompleteKinds(out, args[1:])
		return 0
	case "hook":
		if len(args) == 2 && args[1] == "red-team" {
			return cli.ExitStatus(cmdreview.CmdRedTeamHook(out, errOut), errOut)
		}
		if err := cmdskill.CmdHook(os.Stdin, out, errOut, args[1:]); err != nil {
			fmt.Fprintln(errOut, "error:", err)
			return 1
		}
		return 0
	}
	fn, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(errOut, "spec: unknown command %q\n\n", args[0])
		fmt.Fprint(errOut, cmddoc.Usage)
		return 1
	}
	return cli.ExitStatus(fn(args[1:], out, errOut), errOut)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
