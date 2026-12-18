package cmdgit

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
)

// CmdPush pushes the current branch after running the spec-coverage
// check in-process (FEAT-042) — the same rule the pre-push hook enforces,
// but native: no .git/hooks, no bash.
func CmdPush(out, errOut io.Writer, args []string) error {
	force := false
	for _, a := range args {
		if a == "--force" || a == "-f" {
			force = true
		} else {
			return fmt.Errorf("unexpected argument %q", a)
		}
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	branch := strings.TrimSpace(git.Must(st.Root, "branch", "--show-current"))
	if branch == "" {
		return fmt.Errorf("detached HEAD — nothing to push")
	}
	cfg := config.LoadConfig(st.Root)
	// The push itself is the authoritative no-op check. A local
	// remote-tracking ref can be stale if the remote was rewound since the
	// last fetch, so spec never uses it to skip the default push.
	remote := gateRemote(cfg.PushCommand)
	if force {
		fmt.Fprintln(errOut, "note: --force — coverage check bypassed")
	} else if os.Getenv("SPEC_SKIP") == "1" {
		fmt.Fprintln(errOut, "note: SPEC_SKIP=1 — coverage check bypassed")
	} else {
		if err := specCoverageGate(st.Root, pushCoverageRange(st.Root, cfg.PushCommand, branch), "spec push", "SPEC_SKIP=1 spec push, or spec push --force", errOut); err != nil {
			return err
		}
	}
	argv, err := pushArgv(cfg.PushCommand, branch, force)
	if err != nil {
		return err
	}
	pushReportedUpToDate, err := runPushArgvCapture(st.Root, argv, out, errOut)
	if err != nil {
		return err
	}
	route := pushRoute(argv, branch, cfg.PushCommand)
	upToDate := !force && remote != "" && pushReportedUpToDate
	if upToDate && strings.TrimSpace(cfg.PushCommand) == "" {
		fmt.Fprintf(out, "already up to date (%s/%s)\n", remote, branch)
	} else if upToDate {
		fmt.Fprintf(out, "already up to date (%s/%s); ran push_command (%s)\n", remote, branch, route)
	} else {
		fmt.Fprintf(out, "pushed %s\n", route)
	}
	return nil
}

// gateRemote extracts the remote name from a push_command; see gitpkg.GateRemote.
func gateRemote(pushCommand string) string { return git.GateRemote(pushCommand) }

// specCoverageGate refuses a push range that changes files outside
// specs/ and .spec/ without a spec change, unless every new commit
// attests spec-neutrality (Spec-Exempt trailer or non-feat: prefix).
// Callers bypass it for SPEC_SKIP=1 — same contract as the pre-push
// hook — or for spec push's explicit --force one-shot escape.
func specCoverageGate(root, rangeSpec, command, bypass string, errOut io.Writer) error {
	return git.SpecCoverageGate(root, rangeSpec, command, bypass, errOut)
}

// outputLines splits newline-delimited command output.
func outputLines(s string) []string { return git.OutputLines(s) }

// coveragePathFlags classifies a changed-path set.
func coveragePathFlags(files []string) (outside, covered bool) {
	return git.CoveragePathFlags(files)
}

// unattestedCommits returns display strings for non-merge commits lacking
// a Spec-Exempt trailer or non-feat conventional-commit subject.
func unattestedCommits(root string, shas []string) []string {
	return git.UnattestedCommits(root, shas)
}

// pushArgv renders the configured push_command into argv.
func pushArgv(pushCommand, ref string, force bool) ([]string, error) {
	return git.PushArgv(pushCommand, ref, force)
}

// pushCoverageRange compares HEAD with the destination's tracking ref.
func pushCoverageRange(root, pushCommand, branch string) string {
	return git.PushCoverageRange(root, pushCommand, branch)
}

// pushRoute describes the pushed source and target.
func pushRoute(argv []string, ref, pushCommand string) string {
	return git.PushRoute(argv, ref, pushCommand)
}

func runPushArgvCapture(root string, argv []string, out, errOut io.Writer) (bool, error) {
	return git.RunPushCapture(root, argv, out, errOut)
}

func runPushArgv(root string, argv []string, out, errOut io.Writer) error {
	return git.RunPush(root, argv, out, errOut)
}
