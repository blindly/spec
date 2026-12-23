package cmdspec

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
)

func CmdDraftFeature(out, errOut io.Writer, title string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	template, custom, err := repo.SpecTemplate(st.Root, "feature", title)
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	ag, aerr := agent.ResolveFor(cfg, config.DesignAgent)
	if aerr != nil {
		fmt.Fprintln(errOut, "warning:", aerr, "— falling back to heuristic draft")
	}
	if ag != nil {
		prompt := fmt.Sprintf(repo.DraftPromptFmt, title,
			template, repo.RepoContext(st, 50))
		fmt.Fprintf(out, "Drafting %q via %s…\n", title, ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			fmt.Fprintln(errOut, "warning:", err, "— falling back to heuristic draft")
		} else {
			body := agent.Body(output)
			if !strings.Contains(body, "# ") {
				fmt.Fprintln(errOut, "warning: agent returned no markdown body — falling back to heuristic draft")
				agent.DumpOutput(errOut, output)
			} else {
				s, err := st.Create("feature", title, body, nil)
				if err != nil {
					return err
				}
				fmt.Fprintln(out, "Drafted", s.Path, "via", ag.Name)
				return nil
			}
		}
	}
	if custom {
		s, err := st.Create("feature", title, template, nil)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Drafted", s.Path)
		return nil
	}
	// Offline fallback: infer relevant requirements by matching
	// title keywords against requirement text in project specs.
	words := map[string]bool{}
	for _, w := range regexp.MustCompile(`[a-z0-9]+`).FindAllString(strings.ToLower(title), -1) {
		words[w] = true
	}
	var reqs []string
	for _, s := range st.Specs() {
		if s.Type() != "project" {
			continue
		}
		for _, line := range strings.Split(s.Body, "\n") {
			m := repo.ReqPattern.FindString(line)
			if m == "" {
				continue
			}
			for w := range words {
				if len(w) > 3 && strings.Contains(strings.ToLower(line), w) {
					reqs = append(reqs, m)
					break
				}
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n## Summary\n\nTODO: generated draft — expand this summary.\n\n", title)
	b.WriteString("## Motivation\n\nTODO\n\n## Requirements\n\nAddresses:")
	if len(reqs) == 0 {
		b.WriteString(" TODO (no matching requirements detected)")
	} else {
		b.WriteString(" " + strings.Join(reqs, ", "))
	}
	b.WriteString("\n\n## Design\n\nTODO\n\n## Acceptance Criteria\n\n- [ ] TODO\n")
	s, err := st.Create("feature", title, b.String(), nil)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Drafted", s.Path)
	if len(reqs) > 0 {
		fmt.Fprintln(out, "Linked requirements:", strings.Join(reqs, ", "))
	}
	return nil
}
