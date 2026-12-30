package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/proc"
)

// Agent is a resolved LLM CLI invocation: Argv may contain {prompt}
// (replaced by the prompt) or {prompt-file} (replaced by the path of a temp
// file holding the prompt); otherwise the prompt is written to stdin.
type Agent struct {
	Name       string
	Argv       []string
	Env        []string
	MinimalEnv bool
	EnvRoot    string // repository against which class grants are resolved
	Timeout    int
}

// KnownAdapters maps a name to argv; {prompt} and {prompt-file} are the
// prompt placeholders. Adapters whose non-interactive mode can't read the
// prompt from stdin use {prompt-file} (devin, aider, vibe); gemini keeps
// the flag fused to {prompt} so an oversized prompt drops the whole
// argument and stdin becomes the prompt — bare `gemini` reads stdin.
var KnownAdapters = map[string][]string{
	"claude":   {"claude", "-p", "{prompt}"},
	"devin":    {"devin", "--print", "--permission-mode", "smart", "--prompt-file", "{prompt-file}"},
	"gemini":   {"gemini", "--prompt={prompt}"},
	"codex":    {"codex", "exec", "--skip-git-repo-check", "--dangerously-bypass-approvals-and-sandbox", "{prompt}"},
	"aider":    {"aider", "--message-file", "{prompt-file}"},
	"opencode": {"opencode", "run", "{prompt}"},
	"amp":      {"amp", "-x", "{prompt}"},
	"cline":    {"cline", "{prompt}"},
	"vibe":     {"vibe", "--auto-approve", "--prompt-file", "{prompt-file}"},
	"freehand": {"freehand", "-p", "-"},
}

type adapterStructuredOptions struct {
	modelFlag  string
	effortFlag string
}

// adapterStructuredOptionFlags lists only flags verified against each CLI.
// Unsupported adapters reject structured settings rather than guessing.
var adapterStructuredOptionFlags = map[string]adapterStructuredOptions{
	"claude":   {"--model", "--effort"},
	"freehand": {"--model", "--effort"},
	"codex":    {"--model", ""},
	"devin":    {"--model", ""},
}

// SupportsStructuredModel reports whether name accepts a --model flag.
func SupportsStructuredModel(name string) bool {
	return adapterStructuredOptionFlags[name].modelFlag != ""
}

// SupportsStructuredEffort reports whether name accepts a --effort flag.
func SupportsStructuredEffort(name string) bool {
	return adapterStructuredOptionFlags[name].effortFlag != ""
}

// TimeoutError is returned when the agent is killed by its timeout; apply
// checks for it because a timed-out agent may still have finished.
type TimeoutError struct {
	Name string
	Secs int
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("agent %s timed out after %ds", e.Name, e.Secs)
}

// Configured reports whether an agent is configured — agent_cmd or a named
// agent. Used where the agent is a default (commit messages), distinct from
// an explicit request which errors via Resolve.
func Configured(cfg config.Config) bool {
	s, err := cfg.AgentSettings(config.BaseAgent)
	return err != nil || s.Command != "" || (s.Name != "" && s.Name != "none")
}

// Resolve picks the base agent per config.
func Resolve(cfg config.Config) (*Agent, error) {
	return ResolveFor(cfg, config.BaseAgent)
}

func injectAdapterOption(argv []string, flag, value string) []string {
	at := len(argv)
	for i, arg := range argv {
		if strings.Contains(arg, "{prompt}") || strings.Contains(arg, "{prompt-file}") {
			at = i
			// Insert before the flag/value pair, not between --prompt-file
			// (or another adapter's prompt-file flag) and its argument.
			if arg == "{prompt-file}" && i > 1 && strings.HasPrefix(argv[i-1], "-") {
				at--
			}
			break
		}
	}
	out := append(make([]string, 0, len(argv)+2), argv[:at]...)
	out = append(out, flag, value)
	return append(out, argv[at:]...)
}

// AdapterArgvWithStructuredOptions injects configured model/effort flags into
// an adapter argv, rejecting setters the CLI does not support.
func AdapterArgvWithStructuredOptions(s config.AgentSettings, argv []string) ([]string, error) {
	if s.Model == "" && s.Effort == "" {
		return argv, nil
	}
	flags := adapterStructuredOptionFlags[s.Name]
	out := append([]string{}, argv...)
	if s.Model != "" {
		if flags.modelFlag == "" {
			return nil, fmt.Errorf("%s: agent %q does not support structured model settings", s.ModelSetting.Source(), s.Name)
		}
		out = injectAdapterOption(out, flags.modelFlag, s.Model)
	}
	if s.Effort != "" {
		if flags.effortFlag == "" {
			return nil, fmt.Errorf("%s: agent %q does not support structured effort settings", s.EffortSetting.Source(), s.Name)
		}
		out = injectAdapterOption(out, flags.effortFlag, s.Effort)
	}
	return out, nil
}

// ResolveFor resolves the agent for one class. Returns (nil, nil) when no
// agent is configured, and (nil, err) when one is configured but unusable —
// callers can then warn or fail rather than silently degrading.
func ResolveFor(cfg config.Config, class config.AgentClass) (*Agent, error) {
	s, err := cfg.AgentSettings(class)
	if err != nil {
		return nil, err
	}
	a := &Agent{Name: s.Name, Env: s.Grants, MinimalEnv: s.Minimal}
	if class != config.BaseAgent {
		a.Timeout = s.Timeout
		if (s.Environment.Key == string(class)+"_agent_env" || s.Environment.Key == "agents."+string(class)+".env") && cfg.AgentFiles[0].Path != "" {
			a.EnvRoot = filepath.Dir(filepath.Dir(cfg.AgentFiles[0].Path))
		}
	}
	if s.Command != "" {
		argv, err := git.SplitArgs(s.Command)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Launch.Source(), err)
		}
		if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
			return nil, fmt.Errorf("%s: expected a non-empty executable", s.Launch.Source())
		}
		a.Name, a.Argv = "custom", argv
		return a, nil
	}
	if s.Name == "" || s.Name == "none" {
		return nil, nil
	}
	argv, ok := KnownAdapters[s.Name]
	if !ok {
		return nil, fmt.Errorf("%s: unknown agent %q (want one of: claude, devin, gemini, codex, aider, opencode, amp, cline, vibe, freehand)", s.Launch.Source(), s.Name)
	}
	if _, err := exec.LookPath(argv[0]); err != nil {
		return nil, fmt.Errorf("%s: agent %q configured but %q not found on PATH", s.Launch.Source(), s.Name, argv[0])
	}
	argv, err = AdapterArgvWithStructuredOptions(s, argv)
	if err != nil {
		return nil, err
	}
	a.Argv = argv
	return a, nil
}

// MaxArgBytes is the largest prompt passed as one argv entry; a bigger
// prompt drops the {prompt} placeholder and is written to the agent's
// stdin — the same delivery used when {prompt} is absent. Linux caps a
// single argv entry at MAX_ARG_STRLEN (128 KiB → E2BIG); Windows
// CreateProcess caps the entire command line at 32767 UTF-16 chars ("The
// filename or extension is too long"), so the limit is lower there. len
// in bytes is a conservative proxy for the char count — every UTF-8 char
// takes ≥1 byte.
var MaxArgBytes = 120 * 1024

func init() {
	if runtime.GOOS == "windows" {
		MaxArgBytes = 30 * 1024
	}
}

var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// unquoteValue strips one layer of matching quotes, matching config.Unquote.
func unquoteValue(v string) string { return config.Unquote(v) }

// SecretLoader returns the secret facts for a repo root, keyed by fact name:
// the values NAME=secret_key grants resolve to.
var SecretLoader func(root string) map[string]string

// Environment builds the child env for a run. grants nil means inherit the
// full environment; a non-nil slice means a minimal env plus the granted
// names/secret references. secrets resolves NAME=secret_key grants.
func Environment(root string, grants []string, secrets map[string]string, unquote func(string) string) ([]string, error) {
	if grants == nil {
		return nil, nil
	}
	env := []string{}
	inherit := func(name string) {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	for _, name := range []string{"PATH", "HOME", "TMPDIR"} {
		inherit(name)
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"USERPROFILE", "TEMP", "TMP", "SYSTEMROOT", "COMSPEC", "PATHEXT"} {
			inherit(name)
		}
	}
	if len(grants) == 0 {
		return env, nil
	}
	for _, grant := range grants {
		name, key, inject := strings.Cut(unquote(grant), "=")
		if !envNamePattern.MatchString(name) {
			return nil, fmt.Errorf("agent_env: expected NAME or NAME=secret_key")
		}
		if !inject {
			inherit(name)
			continue
		}
		value, ok := secrets[key]
		if !ok {
			return nil, fmt.Errorf("agent_env: %s refers to undefined secret fact %q", name, key)
		}
		if strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("agent_env: secret fact %q contains a NUL byte", key)
		}
		env = append(env, name+"="+value)
	}
	return env, nil
}

// Run sends prompt to the agent and returns its stdout. dir is the cwd.
func (a *Agent) Run(prompt, dir string, timeoutSecs int) (string, error) {
	return a.RunLive(prompt, dir, timeoutSecs, nil)
}

// RunLive is Run plus optional live streaming: when live is non-nil the
// agent's stdout is tee'd to it while also being captured for the caller.
func (a *Agent) RunLive(prompt, dir string, timeoutSecs int, live io.Writer) (string, error) {
	return a.run(context.Background(), prompt, dir, timeoutSecs, live)
}

// RunContext is Run with an additional caller-controlled deadline or cancellation.
func (a *Agent) RunContext(ctx context.Context, prompt, dir string, timeoutSecs int) (string, error) {
	return a.run(ctx, prompt, dir, timeoutSecs, nil)
}

func (a *Agent) run(ctx context.Context, prompt, dir string, timeoutSecs int, live io.Writer) (string, error) {
	grants := a.Env
	if a.MinimalEnv && grants == nil {
		grants = []string{}
	}
	envRoot := dir
	if a.EnvRoot != "" {
		envRoot = a.EnvRoot
	}
	var secrets map[string]string
	if SecretLoader != nil {
		secrets = SecretLoader(envRoot)
	}
	env, err := Environment(envRoot, grants, secrets, unquoteValue)
	if err != nil {
		return "", err
	}
	var argv []string
	usesPlaceholder := false
	var promptFile string
	defer func() {
		if promptFile != "" {
			os.Remove(promptFile)
		}
	}()
	for _, arg := range a.Argv {
		switch {
		case strings.Contains(arg, "{prompt}"):
			if sub := strings.ReplaceAll(arg, "{prompt}", prompt); len(sub) <= MaxArgBytes {
				usesPlaceholder = true
				argv = append(argv, sub)
			}
		case strings.Contains(arg, "{prompt-file}"):
			if promptFile == "" {
				f, err := os.CreateTemp("", "spec-prompt-*")
				if err != nil {
					return "", fmt.Errorf("prompt file: %w", err)
				}
				if _, err := f.WriteString(prompt); err != nil {
					f.Close()
					return "", fmt.Errorf("prompt file: %w", err)
				}
				if err := f.Close(); err != nil {
					return "", fmt.Errorf("prompt file: %w", err)
				}
				promptFile = f.Name()
			}
			usesPlaceholder = true
			argv = append(argv, strings.ReplaceAll(arg, "{prompt-file}", promptFile))
		default:
			argv = append(argv, arg)
		}
	}
	if len(argv) == 0 {
		return "", fmt.Errorf("agent %s has no executable in argv", a.Name)
	}
	if a.Timeout > 0 {
		timeoutSecs = a.Timeout
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSecs)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	proc.Isolate(cmd)
	// A descendant holding the pipes must not stall Wait past the deadline.
	cmd.WaitDelay = time.Second
	if !usesPlaceholder {
		cmd.Stdin = strings.NewReader(prompt)
	}
	var out, errOut bytes.Buffer
	if live != nil {
		cmd.Stdout = io.MultiWriter(&out, live)
	} else {
		cmd.Stdout = &out
	}
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("agent %s: %w", a.Name, ctx.Err())
		}
		if runCtx.Err() == context.DeadlineExceeded {
			return "", &TimeoutError{Name: a.Name, Secs: timeoutSecs}
		}
		if errors.Is(err, exec.ErrWaitDelay) {
			_ = proc.KillGroup(cmd)
			return "", fmt.Errorf("agent %s left descendants running (killed process group)", a.Name)
		}
		return "", fmt.Errorf("agent %s failed: %v: %s", a.Name, err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}
