// Package git holds spec's Git plumbing that is independent of the spec
// store: process runners, push-command parsing, the spec-coverage gate
// helpers, and commit-message attestation predicates.
package git

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Out runs a git command in dir and returns combined output.
func Out(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	return string(b), err
}

// Must runs Out for queries that must succeed; it returns "" on error.
func Must(dir string, args ...string) string {
	out, err := Out(dir, args...)
	if err != nil {
		return ""
	}
	return out
}

// SplitArgs splits a command line into argv using POSIX-shell quoting rules
// only (no expansion, globbing, pipes, or redirects).
func SplitArgs(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inArg := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return nil, fmt.Errorf("unterminated single quote in %q", s)
			}
			cur.WriteString(s[i+1 : i+1+j])
			i += j + 1
			inArg = true
		case c == '"':
			i++
			for ; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
					i++
				}
				cur.WriteByte(s[i])
			}
			if i >= len(s) {
				return nil, fmt.Errorf("unterminated double quote in %q", s)
			}
			inArg = true
		case c == '\\':
			if i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			}
			inArg = true
		case c == ' ' || c == '\t' || c == '\n':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteByte(c)
			inArg = true
		}
	}
	if inArg {
		args = append(args, cur.String())
	}
	return args, nil
}

// GateRemote extracts the remote name from a push_command shaped like
// `git push [options] <remote> ...`; anything else returns "".
func GateRemote(pushCommand string) string {
	if strings.TrimSpace(pushCommand) == "" {
		return "origin"
	}
	argv, err := SplitArgs(pushCommand)
	if err != nil {
		return ""
	}
	positional := PushPositional(argv)
	if len(positional) == 0 {
		return ""
	}
	return positional[0]
}

// PushPositional returns the positional arguments of an argv shaped like
// `git push [options] [<remote> [<refspec>...]]`.
func PushPositional(argv []string) []string {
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
			if pushOptionTakesValue(a) {
				i++
			}
			continue
		}
		positional = append(positional, a)
	}
	return positional
}

func pushOptionTakesValue(arg string) bool {
	if strings.Contains(arg, "=") {
		return false
	}
	switch arg {
	case "-o", "--push-option", "--receive-pack", "--exec", "--repo":
		return true
	}
	return false
}

// PushArgv renders a configured push_command into argv — {ref}/{branch}
// expand to the pushed ref, {force} to --force-with-lease. Absent config
// means `git push origin <ref>`.
func PushArgv(pushCommand, ref string, force bool) ([]string, error) {
	tpl := strings.TrimSpace(pushCommand)
	if tpl == "" {
		argv := []string{"git", "push", "origin", ref}
		if force {
			argv = append([]string{"git", "push", "--force-with-lease"}, argv[2:]...)
		}
		return argv, nil
	}
	argv, err := SplitArgs(tpl)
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
				continue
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

// PushTarget finds the destination of a refspec matching ref (or HEAD).
func PushTarget(argv []string, ref string, matchHEAD bool) (string, bool) {
	positional := PushPositional(argv)
	if len(positional) < 2 {
		return "", false
	}
	for _, spec := range positional[1:] {
		source, dst := parseRefspec(spec)
		if refspecMatches(source, ref) || (matchHEAD && source == "HEAD") {
			return dst, true
		}
	}
	return "", false
}

func parseRefspec(spec string) (source, target string) {
	spec = strings.TrimPrefix(spec, "+")
	parts := strings.SplitN(spec, ":", 2)
	source = parts[0]
	target = source
	if len(parts) == 2 {
		target = parts[1]
	}
	return source, target
}

func refspecMatches(source, ref string) bool {
	return source == ref || source == "refs/heads/"+ref || source == "refs/tags/"+ref
}

// ShortRef trims a refs/heads/ or refs/tags/ prefix.
func ShortRef(ref string) string {
	for _, prefix := range []string{"refs/heads/", "refs/tags/"} {
		if strings.HasPrefix(ref, prefix) {
			return strings.TrimPrefix(ref, prefix)
		}
	}
	return ref
}

// PushCoverageRange compares HEAD with the destination's tracking ref.
func PushCoverageRange(root, pushCommand, branch string) string {
	argv, _ := PushArgv(pushCommand, branch, false)
	remote := GateRemote(pushCommand)
	if remote != "" {
		target, matched := PushTarget(argv, branch, true)
		if !matched && len(PushPositional(argv)) == 1 {
			target = branch
		}
		if target != "" && (!strings.HasPrefix(target, "refs/") || strings.HasPrefix(target, "refs/heads/")) {
			trackingRef := "refs/remotes/" + remote + "/" + strings.TrimPrefix(target, "refs/heads/")
			if _, err := Out(root, "show-ref", "--verify", "--quiet", trackingRef); err == nil {
				return trackingRef + "..HEAD"
			}
		}
	}
	return "HEAD --not --remotes"
}

// PushRoute describes the pushed source and, when configured, its target.
func PushRoute(argv []string, ref, pushCommand string) string {
	remote := GateRemote(pushCommand)
	if remote == "" {
		return ref + " via push_command"
	}
	target, matched := PushTarget(argv, ref, false)
	if !matched {
		return fmt.Sprintf("%s (%s)", ref, remote)
	}
	if target == "" {
		target = "<deleted>"
	}
	return fmt.Sprintf("%s -> %s (%s)", ref, ShortRef(target), remote)
}

const everythingUpToDate = "Everything up-to-date"

// pushOutputProbe detects git's up-to-date report without retaining output.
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

// RunPushCapture runs a first-party push. SPEC_SKIP is set for the child so
// spec-managed hooks do not re-run the coverage gate already enforced by the
// caller. The boolean reports git's up-to-date output.
func RunPushCapture(root string, argv []string, out, errOut io.Writer) (bool, error) {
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

// RunPush is RunPushCapture for callers that ignore the up-to-date flag.
func RunPush(root string, argv []string, out, errOut io.Writer) error {
	_, err := RunPushCapture(root, argv, out, errOut)
	return err
}

// OutputLines splits newline-delimited command output, dropping empty lines.
func OutputLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSuffix(line, "\r"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// SpecSurfacePath reports whether a repo-relative path belongs to the spec
// surface: spec documents under specs/ and spec system state under .spec/.
// Uncommitted changes there are in-progress spec work, not unrelated
// worktree dirt.
func SpecSurfacePath(f string) bool {
	return strings.HasPrefix(f, "specs/") || strings.HasPrefix(f, ".spec/")
}

// CoveragePathFlags classifies a changed-path set: specs/ coverage makes a
// push spec-covered; anything outside specs/ and .spec/ needs coverage or
// per-commit attestation.
func CoveragePathFlags(files []string) (outside, covered bool) {
	for _, f := range files {
		switch {
		case strings.HasPrefix(f, "specs/"):
			covered = true
		case !SpecSurfacePath(f):
			outside = true
		}
	}
	return outside, covered
}

// SpecExemptMessage reports whether a commit message attests spec-neutral work
// via a Spec-Exempt trailer or a non-feat conventional-commit subject.
func SpecExemptMessage(m string) bool {
	for _, line := range strings.Split(m, "\n") {
		if strings.HasPrefix(line, "Spec-Exempt:") {
			return true
		}
	}
	subject, _, _ := strings.Cut(m, "\n")
	return NonFeatPrefix(subject)
}

// NonFeatPrefixes are the conventional-commit types that attest spec-neutral
// work — everything not "feat".
var NonFeatPrefixes = []string{
	"fix", "docs", "test", "chore", "refactor",
	"perf", "style", "ci", "build", "revert",
}

// NonFeatPrefix reports whether a commit subject uses a non-feat type.
func NonFeatPrefix(subject string) bool {
	for _, t := range NonFeatPrefixes {
		rest, ok := strings.CutPrefix(subject, t)
		if !ok {
			continue
		}
		if strings.HasPrefix(rest, ":") {
			return true
		}
		if strings.HasPrefix(rest, "(") {
			if i := strings.Index(rest, ")"); i > 0 {
				return strings.HasPrefix(rest[i+1:], ":")
			}
		}
	}
	return false
}

// Run runs git in root with a 10s timeout, returning stdout bytes. With
// SPEC_TRACE set, each call's duration is printed to stderr.
func Run(root string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	start := time.Now()
	out, err := cmd.Output()
	if os.Getenv("SPEC_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "[git %4dms] %s\n", time.Since(start).Milliseconds(), strings.Join(args, " "))
	}
	return out, err
}
