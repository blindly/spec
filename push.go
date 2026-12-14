package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	gitpkg "github.com/blindly/spec/internal/git"
)

// cmdPush pushes the current branch after running the spec-coverage
// check in-process (FEAT-042) — the same rule the pre-push hook enforces,
// but native: no .git/hooks, no bash.
func cmdPush(out, errOut io.Writer, args []string) error {
	force := false
	for _, a := range args {
		if a == "--force" || a == "-f" {
			force = true
		} else {
			return fmt.Errorf("unexpected argument %q", a)
		}
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	branch := strings.TrimSpace(mustGit(st.Root, "branch", "--show-current"))
	if branch == "" {
		return fmt.Errorf("detached HEAD — nothing to push")
	}
	cfg := loadConfig(st.Root)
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
func gateRemote(pushCommand string) string { return gitpkg.GateRemote(pushCommand) }

// specCoverageGate refuses a push range that changes files outside
// specs/ and .spec/ without a spec change, unless every new commit
// attests spec-neutrality (Spec-Exempt trailer or non-feat: prefix).
// Callers bypass it for SPEC_SKIP=1 — same contract as the pre-push
// hook — or for spec push's explicit --force one-shot escape.
func specCoverageGate(root, rangeSpec, command, bypass string, errOut io.Writer) error {
	changed := outputLines(mustGit(root, append([]string{"log", "--format=", "--name-only"}, strings.Fields(rangeSpec)...)...))
	outside, covered := coveragePathFlags(changed)
	if !outside || covered {
		return nil
	}
	shas := strings.Fields(mustGit(root, append([]string{"rev-list", "--no-merges"}, strings.Fields(rangeSpec)...)...))
	unmarked := unattestedCommits(root, shas)
	if len(unmarked) == 0 {
		return nil
	}
	fmt.Fprintf(errOut, "%s: code changed without a spec update, and these commits\n", command)
	fmt.Fprintln(errOut, "           lack a 'Spec-Exempt: <reason>' trailer or non-feat: prefix:")
	for _, c := range unmarked {
		fmt.Fprintln(errOut, "            "+c)
	}
	fmt.Fprintln(errOut, "           add or amend a spec under specs/ (see: spec new feature),")
	fmt.Fprintln(errOut, "           re-commit a defect fix with a Spec-Exempt: trailer or")
	fmt.Fprintln(errOut, "           non-feat: prefix, or "+bypass)
	return fmt.Errorf("push blocked — %d unattested commit(s)", len(unmarked))
}

// outputLines splits newline-delimited command output.
func outputLines(s string) []string { return gitpkg.OutputLines(s) }

// coveragePathFlags classifies a changed-path set.
func coveragePathFlags(files []string) (outside, covered bool) {
	return gitpkg.CoveragePathFlags(files)
}

// unattestedCommits returns display strings for non-merge commits lacking
// a Spec-Exempt trailer or non-feat conventional-commit subject.
func unattestedCommits(root string, shas []string) []string {
	var unmarked []string
	for _, sha := range shas {
		body := mustGit(root, "log", "-1", "--format=%B", sha)
		if specExemptMessage(body) {
			continue
		}
		unmarked = append(unmarked, strings.TrimSpace(mustGit(root, "log", "-1", "--format=%h %s", sha)))
	}
	return unmarked
}

// pushArgv renders the configured push_command into argv.
func pushArgv(pushCommand, ref string, force bool) ([]string, error) {
	return gitpkg.PushArgv(pushCommand, ref, force)
}

// pushCoverageRange compares HEAD with the destination's tracking ref.
func pushCoverageRange(root, pushCommand, branch string) string {
	return gitpkg.PushCoverageRange(root, pushCommand, branch)
}

// pushRoute describes the pushed source and target.
func pushRoute(argv []string, ref, pushCommand string) string {
	return gitpkg.PushRoute(argv, ref, pushCommand)
}

func runPushArgvCapture(root string, argv []string, out, errOut io.Writer) (bool, error) {
	return gitpkg.RunPushCapture(root, argv, out, errOut)
}

func runPushArgv(root string, argv []string, out, errOut io.Writer) error {
	return gitpkg.RunPush(root, argv, out, errOut)
}
