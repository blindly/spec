package maintenance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"reflect"
	"strings"
	"time"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/proc"
	"github.com/blindly/spec/internal/repo"
)

// CmdPrecheck runs the pre_commit: list standalone (FEAT-041) — the entry
// point the pre-commit hook calls, and a way to test checks without
// committing.
func CmdPrecheck(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if len(cfg.PreCommit) == 0 {
		fmt.Fprintln(out, "No pre-commit checks configured (set `pre_commit: [cmd, ...]` in config).")
		return nil
	}
	return RunChecks(st.Root, cfg, cfg.PreCommit, out, errOut)
}

// CmdBuild runs the build: command list — the canonical "how do I
// build this repo" entrypoint, standalone like spec verify/precheck.
func CmdBuild(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if len(cfg.Build) == 0 {
		fmt.Fprintln(out, "No build commands configured (set `build: [cmd, ...]` in config).")
		return nil
	}
	return RunChecks(st.Root, cfg, cfg.Build, out, errOut)
}

// CmdClean runs only the explicitly configured cleanup list.
func CmdClean(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if len(cfg.Clean) == 0 {
		fmt.Fprintln(out, "No cleanup commands configured (set `clean: [cmd, ...]` in config).")
		return nil
	}
	return runCommandList(st.Root, cfg, cfg.Clean, "cleanup command", "Cleanup complete.", out, errOut)
}

// CmdDeploy runs the deploy: pipeline — unlike the check lists, deploy
// steps are dependent, so it stops on the first failure.
func CmdDeploy(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if len(cfg.Deploy) == 0 {
		fmt.Fprintln(out, "No deploy commands configured (set `deploy: [cmd, ...]` in config).")
		return nil
	}
	return runPipeline(st.Root, cfg, cfg.Deploy, out, errOut)
}

// CmdAudit runs the audit: command list — non-gating health checks
// (FEAT-117). Nothing else calls it: verify stays the gate, audit only
// reports findings.
func CmdAudit(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if len(cfg.Audit) == 0 {
		fmt.Fprintln(out, "No audit commands configured (set `audit: [cmd, ...]` in config).")
		return nil
	}
	return runAudit(st.Root, cfg, cfg.Audit, out, errOut)
}

// runAudit runs every command like runCommandList, but a command that ran
// and exited non-zero reports a finding (WARN — the npm audit convention),
// which is distinct from a command that could not run at all (FAIL).
// Findings and failures both return non-zero.
func runAudit(root string, cfg config.Config, cmds []string, out, errOut io.Writer) error {
	argvs := make([][]string, len(cmds))
	for i, entry := range cmds {
		argv, err := git.SplitArgs(entry)
		if err != nil {
			return fmt.Errorf("audit %q: %w", entry, err)
		}
		argvs[i] = argv
	}
	findings, broken := 0, 0
	for i, entry := range cmds {
		argv := argvs[i]
		if len(argv) == 0 {
			continue
		}
		fmt.Fprintf(out, "── %s\n", entry)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		proc.Isolate(cmd)
		cmd.Stdout = out
		cmd.Stderr = errOut
		// A descendant holding the pipes must not stall Wait past the deadline.
		cmd.WaitDelay = time.Second
		runErr := cmd.Run()
		cancel()
		var exitErr *exec.ExitError
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			fmt.Fprintf(out, "FAIL  %s (timed out after %ds)\n", entry, cfg.AgentTimeout)
			broken++
		case errors.Is(runErr, exec.ErrWaitDelay):
			_ = proc.KillGroup(cmd)
			fmt.Fprintf(out, "FAIL  %s (descendants held output; killed process group)\n", entry)
			broken++
		case errors.As(runErr, &exitErr):
			fmt.Fprintf(out, "WARN  %s (exit %d)\n", entry, exitErr.ExitCode())
			findings++
		case runErr != nil:
			fmt.Fprintf(out, "FAIL  %s (%v)\n", entry, runErr)
			broken++
		default:
			fmt.Fprintf(out, "PASS  %s\n", entry)
		}
	}
	switch {
	case broken > 0:
		return fmt.Errorf("audit: %d finding(s), %d check(s) could not run", findings, broken)
	case findings > 0:
		return fmt.Errorf("audit: %d finding(s)", findings)
	}
	fmt.Fprintln(out, "Audit clean.")
	return nil
}

// CmdProbe streams configured status commands without interpreting their results.
func CmdProbe(ctx context.Context, out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if cfg.ProbesErr != nil {
		return cfg.ProbesErr
	}
	if err := cfg.ConfigError(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("probe interrupted: %w", err)
	}
	if len(cfg.Probes) == 0 {
		_, err := fmt.Fprintln(out, "No probes configured (set `probes: [cmd, ...]` in config).")
		return err
	}

	argvs := make([][]string, len(cfg.Probes))
	for i, entry := range cfg.Probes {
		argv, err := git.SplitArgs(entry)
		if err == nil && (len(argv) == 0 || argv[0] == "") {
			err = errors.New("expected a non-empty executable name")
		}
		if err == nil && strings.ContainsRune(entry, 0) {
			err = errors.New("command contains a NUL byte")
		}
		if err != nil {
			return fmt.Errorf("probes: command %d (%q): %w", i+1, entry, err)
		}
		argvs[i] = argv
	}

	startFailures := 0
	for i, entry := range cfg.Probes {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("probe interrupted: %w", err)
		}
		if _, err := fmt.Fprintf(out, "── %s\n", entry); err != nil {
			return fmt.Errorf("write probe heading: %w", err)
		}
		startErr, err := streamProbe(ctx, st.Root, cfg.AgentTimeout, entry, argvs[i], out, errOut)
		if err != nil {
			return err
		}
		if startErr != nil {
			if _, err := fmt.Fprintf(errOut, "probe %q could not start: %v\n", entry, startErr); err != nil {
				return fmt.Errorf("write probe start diagnostic: %w", err)
			}
			startFailures++
		}
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("probe interrupted: %w", err)
	}
	if startFailures > 0 {
		return fmt.Errorf("%d probe(s) could not start", startFailures)
	}
	return nil
}

// streamProbe separates start errors (which allow later probes to run) from
// interruption and output errors (which stop the invocation).
func streamProbe(parent context.Context, root string, timeout int, entry string, argv []string, out, errOut io.Writer) (startErr, err error) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = root
	proc.Isolate(cmd)
	stdout, stderr := &probeOutput{dst: out, cancel: cancel}, &probeOutput{dst: errOut, cancel: cancel}
	// Match os/exec's serialization when callers use the same writer for both streams.
	if reflect.ValueOf(out).Comparable() && out == errOut {
		stderr = stdout
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// A descendant that inherits the pipes must not stall timeout or cancellation.
	cmd.WaitDelay = time.Second
	startErr = cmd.Start()
	var waitErr error
	if startErr == nil {
		waitErr = cmd.Wait()
	}
	// exec.Wait can return a process exit error in preference to a write error.
	if err := stdout.err; err != nil {
		return nil, fmt.Errorf("probe %q: write output: %w", entry, err)
	}
	if err := stderr.err; err != nil {
		return nil, fmt.Errorf("probe %q: write stderr: %w", entry, err)
	}
	if err := parent.Err(); err != nil {
		return nil, fmt.Errorf("probe %q interrupted: %w", entry, err)
	}

	var exitErr *exec.ExitError
	var outcome string
	switch {
	case errors.Is(startErr, context.DeadlineExceeded) || waitErr != nil && ctx.Err() == context.DeadlineExceeded:
		outcome = fmt.Sprintf("timed out after %ds", timeout)
	case startErr != nil:
		return startErr, nil
	case errors.Is(waitErr, exec.ErrWaitDelay):
		// The leader exited while descendants hold the output pipes, so the
		// context never fired its cancellation — reap the group explicitly.
		_ = proc.KillGroup(cmd)
		outcome = "exited while descendants still ran (killed process group)"
	case errors.As(waitErr, &exitErr):
		outcome = exitErr.Error()
	case waitErr != nil:
		return nil, fmt.Errorf("probe %q: %w", entry, waitErr)
	default:
		return nil, nil
	}
	if _, err := fmt.Fprintf(errOut, "probe %q: %s\n", entry, outcome); err != nil {
		return nil, fmt.Errorf("write probe outcome: %w", err)
	}
	return nil, nil
}

// probeOutput forwards output immediately and records errors independently of
// the child process's exit status. It is read only after exec has joined its
// copy goroutines.
type probeOutput struct {
	dst    io.Writer
	cancel context.CancelFunc
	err    error
}

func (w *probeOutput) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.err = err
		w.cancel()
	}
	return n, err
}

// runPipeline runs commands in order, stopping at the first failure —
// the semantics for dependent steps (deploy:). Otherwise identical to
// runChecks: plain argv, agent_timeout per command.
func runPipeline(root string, cfg config.Config, cmds []string, out, errOut io.Writer) error {
	for _, step := range cmds {
		argv, err := git.SplitArgs(step)
		if err != nil {
			return fmt.Errorf("deploy %q: %w", step, err)
		}
		if len(argv) == 0 {
			continue
		}
		fmt.Fprintf(out, "── %s\n", step)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		proc.Isolate(cmd)
		cmd.Stdout = out
		cmd.Stderr = errOut
		// A descendant holding the pipes must not stall Wait past the deadline.
		cmd.WaitDelay = time.Second
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			return fmt.Errorf("deploy %q timed out after %ds", step, cfg.AgentTimeout)
		case errors.Is(runErr, exec.ErrWaitDelay):
			_ = proc.KillGroup(cmd)
			return fmt.Errorf("deploy %q left descendants running (killed process group)", step)
		case runErr != nil:
			return fmt.Errorf("deploy %q failed: %w", step, runErr)
		}
		fmt.Fprintf(out, "OK    %s\n", step)
	}
	fmt.Fprintln(out, "Deploy complete.")
	return nil
}

func RunChecks(root string, cfg config.Config, checks []string, out, errOut io.Writer) error {
	return runCommandList(root, cfg, checks, "check", "All checks passed.", out, errOut)
}

// runCommandList runs every command in root; all run even if one fails.
// Commands are split with splitArgs and all are parsed before any runs,
// so a quoting error runs nothing.
func runCommandList(root string, cfg config.Config, cmds []string, label, success string, out, errOut io.Writer) error {
	argvs := make([][]string, len(cmds))
	for i, entry := range cmds {
		argv, err := git.SplitArgs(entry)
		if err != nil {
			return fmt.Errorf("%s %q: %w", label, entry, err)
		}
		argvs[i] = argv
	}
	failed := 0
	for i, entry := range cmds {
		argv := argvs[i]
		if len(argv) == 0 {
			continue
		}
		fmt.Fprintf(out, "── %s\n", entry)
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.AgentTimeout)*time.Second)
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = root
		proc.Isolate(cmd)
		cmd.Stdout = out
		cmd.Stderr = errOut
		// A descendant holding the pipes must not stall Wait past the deadline.
		cmd.WaitDelay = time.Second
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			fmt.Fprintf(out, "FAIL  %s (timed out after %ds)\n", entry, cfg.AgentTimeout)
			failed++
		case errors.Is(runErr, exec.ErrWaitDelay):
			_ = proc.KillGroup(cmd)
			fmt.Fprintf(out, "FAIL  %s (descendants held output; killed process group)\n", entry)
			failed++
		case runErr != nil:
			fmt.Fprintf(out, "FAIL  %s (%v)\n", entry, runErr)
			failed++
		default:
			fmt.Fprintf(out, "PASS  %s\n", entry)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d %s(s) failed", failed, label)
	}
	fmt.Fprintln(out, success)
	return nil
}
