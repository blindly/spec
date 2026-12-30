package skilldata

import (
	"embed"
)

// EmbeddedSkillFS carries complete managed operational skill directories,
// including helper files such as pre-operation hooks. These payloads are the
// bootstrap/update sources for managed global library copies.
//
//go:embed spec spec-ready patterns red-team
var EmbeddedSkillFS embed.FS

func SpecSkillPayload() string {
	data, err := EmbeddedSkillFS.ReadFile("spec/SKILL.md")
	if err != nil {
		return ""
	}
	return string(data)
}
