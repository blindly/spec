//go:build unix

package maintenance

import (
	"os/exec"
	"syscall"
)

// killProcessGroup makes cmd's context cancellation (timeout or interrupt)
// kill the probe's whole process group, not just the direct child — a probe
// that backgrounds helpers must not leave them running past its timeout.
func killProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd) }
}

// killGroup SIGKILLs every process in cmd's group. The group outlives its
// leader, so this still reaps descendants after the direct child has exited
// (e.g. when WaitDelay expired because they hold the output pipes).
func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
