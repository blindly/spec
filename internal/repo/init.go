package repo

import (
	"io"
	"os"
	"path/filepath"

	"github.com/blindly/spec/internal/config"
)

// InitFiles creates the spec directories and seeds missing repository files.
// Skill installation and presets are coordinated separately by the init command.
func InitFiles() error {
	for _, dir := range []string{
		ConfigDir,
		filepath.Join(SpecDir, "project"),
		filepath.Join(SpecDir, "features"),
		filepath.Join(SpecDir, "adr"),
		filepath.Join(SpecDir, "imported"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	configPath := filepath.Join(ConfigDir, "config.yml")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if err := os.WriteFile(configPath, []byte(config.RepoConfigTemplate), 0o644); err != nil {
			return err
		}
	}
	facts := filepath.Join(ConfigDir, "facts.yml")
	if _, err := os.Stat(facts); os.IsNotExist(err) {
		seed := `# Definite project facts — referenced in specs as {fact:key}
# domain: exemplo.pt
# phone: "+351 210 000 000"
# company_name: Empresa Lda
`
		if err := os.WriteFile(facts, []byte(seed), 0o644); err != nil {
			return err
		}
	}
	if err := EnsureAgentPointers(".", io.Discard); err != nil {
		return err
	}
	return nil
}
