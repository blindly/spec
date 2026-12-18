package cmdreview

import (
	"os"
	"path/filepath"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/spec"
)

// LastChanged maps spec file paths to the date (YYYY-MM-DD) they last
// changed: the newest git commit touching each file, from the history
// already loaded in g. Files git doesn't know about (or no git at all) fall
// back to the file's modification time.
func LastChanged(st spec.Store, g *git.Repo, specs []spec.Spec) map[string]string {
	dates := map[string]string{}
	if g != nil {
		for _, c := range g.Commits { // newest first: the first date seen wins
			for _, f := range c.Files {
				p := filepath.Join(st.Root, filepath.FromSlash(f))
				if _, seen := dates[p]; !seen {
					dates[p] = c.Date
				}
			}
		}
	}
	for _, s := range specs {
		if _, ok := dates[s.Path]; ok {
			continue
		}
		if fi, err := os.Stat(s.Path); err == nil {
			dates[s.Path] = fi.ModTime().Format("2006-01-02")
		}
	}
	return dates
}
