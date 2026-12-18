package cmdupdate

import (
	"io"
)

func CmdUpdateArgs(a []string, o, e io.Writer) error {
	tag := ""
	verbose := false
	for _, arg := range a {
		if arg == "--verbose" || arg == "-v" {
			verbose = true
		} else {
			tag = arg
		}
	}
	return CmdUpdate(o, e, tag, verbose)
}
