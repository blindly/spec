package cmdreport

import (
	"github.com/blindly/spec/internal/cli"
)

// The ps JSON projection lives in internal/cli; these aliases keep root
// callers and tests on the historical names.
type jsonPsSpec = cli.JSONPsSpec

type jsonPsLastRun = cli.JSONPsLastRun

type PsJSON = cli.PsJSON
