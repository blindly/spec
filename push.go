package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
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

// gateRemote extracts the remote name from a push_command shaped like
// `git push [options] <remote> ...`; anything else returns "" (the gate
// falls back to checking commits not on any remote).
func gateRemote(pushCommand string) string {
	if strings.TrimSpace(pushCommand) == "" {
		return "origin"
	}
	argv, err := splitArgs(pushCommand)
	if err != nil {
		return ""
	}
	positional := gitPushPositional(argv)
	if len(positional) == 0 {
		return ""
	}
	return positional[0]
}

// gitPushPositional returns the positional arguments of an argv shaped
// like `git push [options] [<remote> [<refspec>...]]`. It understands the
// common options users put in push_command enough to find the remote;
// non-git commands return nil.
func gitPushPositional(argv []string) []string {
	if len(argv) < 2 || argv[0] != "git" || argv[1] != "push" {
		return nil
	}
	var positional []string
	for i := 2; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			positional = append(positional, argv[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") {
			if gitPushOptionTakesValue(a) {
				i++
			}
			continue
		}
		positional = append(positional, a)
	}
	return positional
}

func gitPushOptionTakesValue(arg string) bool {
	if strings.Contains(arg, "=") {
		return false
	}
	switch arg {
	case "-o", "--push-option", "--receive-pack", "--exec", "--repo":
		return true
	}
	return false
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

// pushCoverageRange compares HEAD with the destination's tracking ref.
func pushCoverageRange(root, pushCommand, branch string) string {
	argv, _ := pushArgv(pushCommand, branch, false)
	remote := gateRemote(pushCommand)
	if remote != "" {
		target, matched := pushTarget(argv, branch, true)
		if !matched && len(gitPushPositional(argv)) == 1 {
			target = branch
		}
		if target != "" && (!strings.HasPrefix(target, "refs/") || strings.HasPrefix(target, "refs/heads/")) {
			trackingRef := "refs/remotes/" + remote + "/" + strings.TrimPrefix(target, "refs/heads/")
			if _, err := gitOut(root, "show-ref", "--verify", "--quiet", trackingRef); err == nil {
				return trackingRef + "..HEAD"
			}
		}
	}
	return "HEAD --not --remotes"
}

// pushRoute describes the pushed source and, when configured, its target.
func pushRoute(argv []string, ref, pushCommand string) string {
	remote := gateRemote(pushCommand)
	if remote == "" {
		return ref + " via push_command"
	}
	target, matched := pushTarget(argv, ref, false)
	if !matched {
		return fmt.Sprintf("%s (%s)", ref, remote)
	}
	if target == "" {
		target = "<deleted>"
	}
	return fmt.Sprintf("%s -> %s (%s)", ref, shortPushRef(target), remote)
}

func pushTarget(argv []string, ref string, matchHEAD bool) (string, bool) {
	positional := gitPushPositional(argv)
	if len(positional) < 2 {
		return "", false
	}
	for _, spec := range positional[1:] {
		source, dst := parsePushRefspec(spec)
		if pushRefspecMatches(source, ref) || (matchHEAD && source == "HEAD") {
			return dst, true
		}
	}
	return "", false
}

func parsePushRefspec(spec string) (source, target string) {
	spec = strings.TrimPrefix(spec, "+")
	parts := strings.SplitN(spec, ":", 2)
	source = parts[0]
	target = source
	if len(parts) == 2 {
		target = parts[1]
	}
	return source, target
}

func pushRefspecMatches(source, ref string) bool {
	return source == ref || source == "refs/heads/"+ref || source == "refs/tags/"+ref
}

func shortPushRef(ref string) string {
	for _, prefix := range []string{"refs/heads/", "refs/tags/"} {
		if strings.HasPrefix(ref, prefix) {
			return strings.TrimPrefix(ref, prefix)
		}
	}
	return ref
}

// runPushArgvCapture runs a first-party push. SPEC_SKIP is set for the child so
// spec-managed hooks do not re-run the coverage gate already enforced by
// cmdPush/cmdRelease — in particular, a trampoline newer than the installed
// spec binary must not block the release that would publish that binary.
// Foreign hooks are unaffected unless they independently honor SPEC_SKIP.
// Child output streams through so the user sees git's own source, target,
// and remote reporting (or whatever detail a custom push command emits).
// The boolean reports git's up-to-date output without retaining unbounded logs.
func runPushArgvCapture(root string, argv []string, out, errOut io.Writer) (bool, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = root
	env := os.Environ()
	for i, kv := range env {
		if strings.HasPrefix(kv, "SPEC_SKIP=") {
			env = append(env[:i], env[i+1:]...)
			break
		}
	}
	cmd.Env = append(env, "SPEC_SKIP=1")
	probe := &pushOutputProbe{}
	cmd.Stdout = io.MultiWriter(out, probe)
	cmd.Stderr = io.MultiWriter(errOut, probe)
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("push command failed: %w", err)
	}
	return probe.upToDate(), nil
}

const everythingUpToDate = "Everything up-to-date"

// pushOutputProbe detects git's up-to-date report without retaining the
// child output — a custom push command may emit arbitrarily large logs.
type pushOutputProbe struct {
	mu     sync.Mutex
	tail   string
	seenUp bool
}

func (p *pushOutputProbe) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	combined := p.tail + string(data)
	if strings.Contains(combined, everythingUpToDate) {
		p.seenUp = true
	}
	if keep := len(everythingUpToDate) - 1; len(combined) > keep {
		p.tail = combined[len(combined)-keep:]
	} else {
		p.tail = combined
	}
	return len(data), nil
}

func (p *pushOutputProbe) upToDate() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seenUp
}

// runPushArgv is the push runner for callers that do not need to inspect
// the child output.
func runPushArgv(root string, argv []string, out, errOut io.Writer) error {
	_, err := runPushArgvCapture(root, argv, out, errOut)
	return err
}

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
