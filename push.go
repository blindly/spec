package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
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
	// Already on the remote (per the tracking ref) is an honest no-op for
	// the default push. It is not a no-op when forcing — HEAD being an
	// ancestor can mean the remote is ahead and should be rewound — nor
	// for a custom push_command, which may have side effects we must run.
	remote := gateRemote(cfg.PushCommand)
	upToDate := false
	if remote != "" {
		if _, err := gitOut(st.Root, "show-ref", "--verify", "--quiet",
			"refs/remotes/"+remote+"/"+branch); err == nil {
			if _, err := gitOut(st.Root, "merge-base", "--is-ancestor",
				"HEAD", remote+"/"+branch); err == nil {
				upToDate = true
			}
		}
	}
	if upToDate && !force && strings.TrimSpace(cfg.PushCommand) == "" {
		fmt.Fprintf(out, "already up to date (%s/%s)\n", remote, branch)
		return nil
	}
	if force {
		fmt.Fprintln(errOut, "note: --force — coverage check bypassed")
	} else if os.Getenv("SPEC_SKIP") == "1" {
		fmt.Fprintln(errOut, "note: SPEC_SKIP=1 — coverage check bypassed")
	} else {
		// push range: <remote>/<branch>..HEAD when that ref exists, else
		// every commit not on any remote — same rule the hook uses. The
		// remote comes from push_command when it's a parseable `git push
		// <remote> ...`; anything else falls back to --not --remotes
		// (a safe superset — everything unpushed anywhere is checked).
		var rangeSpec string
		if remote != "" {
			if _, err := gitOut(st.Root, "show-ref", "--verify", "--quiet",
				"refs/remotes/"+remote+"/"+branch); err == nil {
				rangeSpec = remote + "/" + branch + "..HEAD"
			}
		}
		if rangeSpec == "" {
			rangeSpec = "HEAD --not --remotes"
		}
		if err := specCoverageGate(st.Root, rangeSpec, errOut); err != nil {
			return err
		}
	}
	argv, err := pushArgv(cfg.PushCommand, branch, force)
	if err != nil {
		return err
	}
	if err := runArgv(st.Root, argv, errOut); err != nil {
		return err
	}
	if upToDate && !force {
		fmt.Fprintf(out, "already up to date (%s/%s); ran push_command\n", remote, branch)
	} else {
		fmt.Fprintf(out, "pushed %s\n", branch)
	}
	return nil
}

// gateRemote extracts the remote name from a push_command shaped like
// `git push <remote> ...`; anything else returns "" (the gate falls back
// to checking commits not on any remote).
func gateRemote(pushCommand string) string {
	if strings.TrimSpace(pushCommand) == "" {
		return "origin"
	}
	argv, err := splitArgs(pushCommand)
	if err != nil || len(argv) < 3 {
		return ""
	}
	if argv[0] == "git" && argv[1] == "push" && !strings.HasPrefix(argv[2], "-") {
		return argv[2]
	}
	return ""
}

// pushArgv renders the configured push_command into argv — {ref} and
// {branch} both expand to the ref being pushed (the current branch for
// `spec push` and release's branch push, the tag for release's tag push)
// — same substitution contract as tasks.py's TASKS_PUSH_COMMAND. Absent
// config means `git push origin <ref>`.
func pushArgv(pushCommand, ref string, force bool) ([]string, error) {
	tpl := strings.TrimSpace(pushCommand)
	if tpl == "" {
		argv := []string{"git", "push", "origin", ref}
		if force {
			argv = append([]string{"git", "push", "--force-with-lease"}, argv[2:]...)
		}
		return argv, nil
	}
	argv, err := splitArgs(tpl)
	if err != nil {
		return nil, fmt.Errorf("push_command: %w", err)
	}
	if len(argv) == 0 {
		return nil, fmt.Errorf("push_command is empty")
	}
	hasForceTpl := false
	var out []string
	for _, a := range argv {
		if strings.Contains(a, "{force}") {
			hasForceTpl = true
			if !force {
				continue // drop the whole token — {force} must stand alone
			}
			a = strings.ReplaceAll(a, "{force}", "--force-with-lease")
		}
		a = strings.ReplaceAll(a, "{branch}", ref)
		a = strings.ReplaceAll(a, "{ref}", ref)
		out = append(out, a)
	}
	if force && !hasForceTpl {
		if len(out) >= 2 && out[0] == "git" && out[1] == "push" {
			out = append([]string{out[0], out[1], "--force-with-lease"}, out[2:]...)
		} else {
			return nil, fmt.Errorf("--force needs {force} in push_command — can't inject into a custom command")
		}
	}
	return out, nil
}

// runArgv executes a push command, printing its output on failure.
func runArgv(root string, argv []string, errOut io.Writer) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = root
	b, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", strings.Join(argv, " "), b)
	}
	return nil
}

// specCoverageGate refuses a push range that changes files outside
// specs/ and .spec/ without a spec change, unless every new commit
// attests spec-neutrality (Spec-Exempt trailer or non-feat: prefix).
// Callers bypass it for SPEC_SKIP=1 — same contract as the pre-push
// hook — or for spec push's explicit --force one-shot escape.
func specCoverageGate(root, rangeSpec string, errOut io.Writer) error {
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
	fmt.Fprintln(errOut, "spec push: code changed without a spec update, and these commits")
	fmt.Fprintln(errOut, "           lack a 'Spec-Exempt: <reason>' trailer or non-feat: prefix:")
	for _, c := range unmarked {
		fmt.Fprintln(errOut, "            "+c)
	}
	fmt.Fprintln(errOut, "           add or amend a spec under specs/ (see: spec new feature),")
	fmt.Fprintln(errOut, "           re-commit a defect fix with a Spec-Exempt: trailer or")
	fmt.Fprintln(errOut, "           non-feat: prefix, SPEC_SKIP=1 spec push, or spec push --force")
	return fmt.Errorf("push blocked — %d unattested commit(s)", len(unmarked))
}

// outputLines splits newline-delimited command output without breaking
// filenames that contain spaces.
func outputLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSuffix(line, "\r"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// coveragePathFlags classifies a changed-path set: specs/ coverage makes a
// push spec-covered; anything outside specs/ and .spec/ needs that coverage
// or per-commit attestation.
func coveragePathFlags(files []string) (outside, covered bool) {
	for _, f := range files {
		switch {
		case strings.HasPrefix(f, "specs/"):
			covered = true
		case !strings.HasPrefix(f, ".spec/"):
			outside = true
		}
	}
	return outside, covered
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
