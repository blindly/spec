package maintenance

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
)

// CmdTui runs the configured dashboard with the caller's terminal streams.
func CmdTui(args []string, in io.Reader, out, errOut io.Writer) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: spec tui (no arguments)")
	}
	root, err := repo.FindRoot(".")
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(root)
	if cfg.TuiErr != nil {
		return cfg.TuiErr
	}
	if cfg.Tui == "" {
		return fmt.Errorf("no dashboard configured; set tui: make dashboard in .spec/config.yml or the global spec config")
	}
	if strings.ContainsRune(cfg.Tui, 0) {
		return fmt.Errorf("tui: command contains a NUL byte")
	}
	argv, err := git.SplitArgs(cfg.Tui)
	if err != nil {
		return fmt.Errorf("tui: invalid command: %w", err)
	}
	if len(argv) == 0 || argv[0] == "" {
		return fmt.Errorf("tui: expected a non-empty executable name")
	}

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errOut

	// The terminal signals both processes in the foreground group. Suppress
	// spec's default SIGINT exit while it waits; the child handles its own.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("tui: could not start %q: %w", argv[0], err)
	}
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code := exit.ExitCode()
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				code = 128 + int(status.Signal())
			}
			return &cli.ExitCodeError{Code: code}
		}
		return fmt.Errorf("tui: waiting for %q: %w", argv[0], err)
	}
	return nil
}
