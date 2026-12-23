//go:build !unix

package maintenance

import "os/exec"

// killProcessGroup is a no-op where process groups are unavailable;
// CommandContext's direct-child kill still applies.
func killProcessGroup(*exec.Cmd) {}

// killGroup can only reach the direct process where process groups are
// unavailable.
func killGroup(cmd *exec.Cmd) error {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	return nil
}
