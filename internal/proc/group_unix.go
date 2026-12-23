//go:build unix

package proc

import (
	"os/exec"
	"syscall"
)

// Isolate makes cmd's context cancellation (timeout or interrupt) kill the
// command's whole process group, not just the direct child — a command that
// backgrounds helpers must not leave them running past its deadline.
func Isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return KillGroup(cmd) }
}

// KillGroup SIGKILLs every process in cmd's group. The group outlives its
// leader, so this still reaps descendants after the direct child has exited
// (e.g. when WaitDelay expired because they hold the output pipes).
func KillGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
