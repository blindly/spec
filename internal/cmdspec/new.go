package cmdspec

import (
	"fmt"
	"io"

	"github.com/blindly/spec/internal/repo"
)

func CmdNew(out, errOut io.Writer, specType, title string) error {
	return CmdNewWithKind(out, errOut, specType, title, "")
}

func CmdNewWithKind(out, errOut io.Writer, specType, title, kind string) error {
	if !repo.ValidTypes[specType] {
		return fmt.Errorf("unknown spec type %q (want project|feature|task|adr|idea)", specType)
	}
	var extra map[string][]string
	if specType == "task" {
		if kind == "" {
			kind = "chore"
		}
		if !repo.ValidTaskKinds[kind] {
			return fmt.Errorf("unknown task kind %q (want bug|refactor|migration|investigation|chore)", kind)
		}
		extra = map[string][]string{"kind": {kind}}
	} else if kind != "" {
		return fmt.Errorf("--kind only applies to task specs")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	body, _, err := repo.SpecTemplate(st.Root, specType, title)
	if err != nil {
		return err
	}
	s, err := st.Create(specType, title, body, extra)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Created", s.Path)
	if specType == "feature" {
		fmt.Fprintf(out, "Before apply with spec-ready, use spec refine %s or add covers: paths for the expected implementation surface.\n", s.ID())
	}
	return nil
}
