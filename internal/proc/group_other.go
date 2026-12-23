//go:build !unix

package proc

import "os/exec"

// Isolate is a no-op where process groups are unavailable;
// CommandContext's direct-child kill still applies.
func Isolate(*exec.Cmd) {}

// KillGroup can only reach the direct process where process groups are
// unavailable.
func KillGroup(cmd *exec.Cmd) error {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	return nil
}
