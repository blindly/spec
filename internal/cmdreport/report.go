package cmdreport

import (
	"io"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/repo"
)

// CmdList prints one aligned line per spec — id, type, status, title, and
// repo-relative path — so users can find an id for spec edit or a path for
// $EDITOR. --paths prints paths only (for xargs/scripts); --all includes
// archived specs, which default views hide (REQ-011).
func CmdList(out, errOut io.Writer, args []string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	return cli.List(st, out, errOut, args)
}

func CmdSearch(out, errOut io.Writer, query string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	return cli.Search(st, out, errOut, query)
}

func CmdExport(out, errOut io.Writer, file string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	return cli.Export(st, out, errOut, file)
}

func CmdTrace(out, errOut io.Writer) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	return cli.Trace(st, out, errOut)
}
