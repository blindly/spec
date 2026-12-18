package cli

import (
	"os"
)

// StdinIsTerminal reports whether stdin is interactive; a var so tests can
// override it.
var StdinIsTerminal = func() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
