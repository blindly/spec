package cmdspec

import (
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

func CmdEdit(out, errOut io.Writer, id string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	s := st.Get(id)
	if s == nil {
		return fmt.Errorf("no spec with id %s", id)
	}
	cfg := config.LoadConfig(st.Root)
	fmt.Fprintf(out, "Opening %s with %s\n", s.Path, cfg.EditorCommand())
	cmd := exec.Command(cfg.EditorCommand(), s.Path)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
