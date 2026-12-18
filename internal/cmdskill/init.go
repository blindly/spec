package cmdskill

import (
	"fmt"
	"io"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// Initialize seeds a repository and its skill installs. If provided,
// configure runs after the default files are seeded but before syncing.
func Initialize(out, errOut io.Writer, configure func() error) error {
	if err := repo.InitFiles(); err != nil {
		return err
	}
	if configure != nil {
		if err := configure(); err != nil {
			return err
		}
	}
	// Install the repo-scope skill set into the repo's agent skill dirs;
	// sync also ensures .gitignore covers those generated dirs. Managed
	// operational skills are global: seed/update their managed library copies
	// and user-level installs without duplicating them into the repo.
	st := spec.Store{Root: "."}
	cfg := config.LoadConfig(".")
	targets := SkillTargets(cfg)
	if _, err := SyncSkills(st, cfg, targets, false, false, true, out); err != nil {
		return err
	}
	if err := CmdSkillGlobal(out, errOut, "sync", "", false, true); err != nil {
		return err
	}
	fmt.Fprintln(out, "Initialized spec repository.")
	return nil
}
