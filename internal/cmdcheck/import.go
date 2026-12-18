package cmdcheck

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

func CmdImport(out, errOut io.Writer, args []string) error {
	snapshot := false
	file := ""
	for _, a := range args {
		switch {
		case a == "--snapshot":
			snapshot = true
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			if file != "" {
				return fmt.Errorf("usage: spec import [--snapshot] <file>")
			}
			file = a
		}
	}
	if file == "" {
		return fmt.Errorf("usage: spec import [--snapshot] <file>")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	title := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	text := spec.ToUTF8(data)
	meta, body := spec.ParseFrontmatter(text)
	if t := spec.MetaGet(meta, "title", ""); t != "" {
		title = t
	} else {
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "# ") {
				title = strings.TrimSpace(line[2:])
				break
			}
		}
	}
	// Carry over the source file's frontmatter keys (status, depends_on,
	// custom metadata); tool-assigned keys win so id/type/source stay sane.
	extra := map[string][]string{}
	for k, vals := range meta {
		switch k {
		case "id", "type", "title", metaSource, metaSourceHash, metaSourceFrozen, metaImportedBodyHash:
		default:
			extra[k] = vals
		}
	}
	extra[metaSource] = []string{sourcePathForMeta(st.Root, file)}
	extra[metaSourceHash] = []string{hashBytes(data)}
	extra[metaImportedBodyHash] = []string{bodyDigest(repo.SubstituteFacts(body, st.Root))}
	if snapshot {
		extra[metaSourceFrozen] = []string{"true"}
	}
	if _, ok := extra["status"]; !ok {
		extra["status"] = []string{"accepted"} // reference doc, not a draft
	}
	s, err := st.Create("imported", title, body, extra)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Imported", file, "->", s.Path)
	if snapshot {
		fmt.Fprintln(out, "  recorded as a frozen snapshot")
	}
	return nil
}
