package cmdreport

import (
	"io"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

// CmdPs lists specs still in flight — the queue, not the dashboard
// (FEAT-035). Sorted by configured status order, then id. It also shows
// the most recent apply-journal run per in-flight spec (FEAT-104) so a
// failed or interrupted apply is visible without rerunning anything.
func CmdPs(out, errOut io.Writer) error {
	return CmdPsArgs(out, errOut, nil)
}

func CmdPsArgs(out, errOut io.Writer, args []string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	return cli.Ps(st, cfg, out, errOut, args)
}

// lastJournalByTarget returns the newest journal entry per target id.
func lastJournalByTarget(root string) map[string]agent.JournalEntry {
	return cli.LastJournalByTarget(root)
}
