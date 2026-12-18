package maintenance

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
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
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		var exitErr *exec.ExitError
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			fmt.Fprintf(out, "FAIL  %s (timed out after %ds)\n", entry, cfg.AgentTimeout)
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
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			return fmt.Errorf("deploy %q timed out after %ds", step, cfg.AgentTimeout)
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
		cmd.Stdout = out
		cmd.Stderr = errOut
		runErr := cmd.Run()
		cancel()
		switch {
		case ctx.Err() == context.DeadlineExceeded:
			fmt.Fprintf(out, "FAIL  %s (timed out after %ds)\n", entry, cfg.AgentTimeout)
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
