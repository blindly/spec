package maintenance

import (
	"fmt"
	"io"
)

func CmdCleanArgs(a []string, o, e io.Writer) error {
	if len(a) != 0 {
		return fmt.Errorf("usage: spec clean (no arguments)")
	}
	return CmdClean(o, e)
}
