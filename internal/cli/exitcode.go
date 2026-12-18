package cli

import (
	"errors"
	"fmt"
	"io"
)

// ExitCodeError carries a process exit code through the command error
// channel. A nil Err means a nonzero exit without an error message — the
// command already printed its outcome (review findings).
type ExitCodeError struct {
	Code int
	Err  error
}

func (e *ExitCodeError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return ""
}

func (e *ExitCodeError) Unwrap() error { return e.Err }

// ExitStatus reports a command error and returns its process exit code.
func ExitStatus(err error, errOut io.Writer) int {
	if err != nil {
		var ec *ExitCodeError
		if errors.As(err, &ec) {
			if ec.Err != nil {
				fmt.Fprintln(errOut, "error:", ec.Err)
			}
			return ec.Code
		}
		fmt.Fprintln(errOut, "error:", err)
		return 1
	}
	return 0
}
