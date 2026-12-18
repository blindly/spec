package cmdreport

import (
	"github.com/blindly/spec/internal/cli"
)

// lsJSON is an alias for the internal/cli projection, kept so tests and
// callers can decode `spec ls --json` output without importing the package.
type lsJSON = cli.LSJSON
