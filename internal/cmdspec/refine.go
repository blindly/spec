package cmdspec

import (
	"fmt"
	"io"
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

func CmdRefine(out, errOut io.Writer, id string) error {
	return Refine(out, errOut, id, false)
}

// Refine improves a spec's body via the agent. Ideas take their own path
// (refineIdea): they always get a type suggestion, which is recorded.
func Refine(out, errOut io.Writer, id string, force bool) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	s := st.Get(id)
	if s == nil {
		return fmt.Errorf("no spec with id %s", id)
	}
	cfg := config.LoadConfig(st.Root)
	ag, err := agent.ResolveFor(cfg, config.DesignAgent)
	if err != nil {
		return err
	}
	if s.IsIdea() {
		return refineIdea(out, errOut, st, cfg, ag, s, force)
	}
	if ag == nil {
		return fmt.Errorf("refine requires an LLM agent (none configured; set agent/agent_cmd in .spec/config.yml)")
	}
	withCoverage := refinesCoverage(cfg, *s)
	prompt := buildRefinePrompt(st, cfg, *s)
	fmt.Fprintf(out, "Refining %s via %s…\n", s.ID(), ag.Name)
	output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
	if err != nil {
		return err
	}
	var proposed []string
	var proposalErr error
	if s.Type() == "feature" {
		output, proposed, proposalErr = extractCoverageProposal(output)
	}
	output, suggested, reason := repo.ExtractTypeSuggestion(output, s.Type())
	body := agent.Body(output)
	if !strings.Contains(body, "# ") {
		agent.DumpOutput(errOut, output)
		return fmt.Errorf("agent returned no markdown body — spec left unchanged")
	}
	if withCoverage && len(proposed) > 0 {
		s.Meta["covers"] = mergeRefineCovers(s.Field("covers"), proposed)
	}
	if err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(s.Meta, body)), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(out, "Refined", s.Path, "via", ag.Name)
	if withCoverage {
		if proposalErr != nil {
			fmt.Fprintf(errOut, "warning: %s ignored malformed SPEC-COVERS proposal: %v\n", s.ID(), proposalErr)
		}
		if len(s.Field("covers")) == 0 {
			fmt.Fprintf(errOut, "warning: %s still has no coverage; the spec-ready gate, when enabled, will block apply until covers: lists the expected implementation paths\n", s.ID())
		}
	}
	if suggested != "" {
		fmt.Fprintf(errOut, "warning: %s may be the wrong type (is %s, agent suggests %s)", s.ID(), s.Type(), suggested)
		if reason != "" {
			fmt.Fprintf(errOut, " — %s", reason)
		}
		fmt.Fprintf(errOut, "\n  type not changed; to switch, create it as: spec new %s %q\n", suggested, s.Title())
	}
	return nil
}

func buildRefinePrompt(st spec.Store, cfg config.Config, s spec.Spec) string {
	context := repo.RepoContext(st, 50)
	if index := cmdreview.PatternIndex(st.Root); index != "" {
		context += fmt.Sprintf("## Project pattern index (.spec/patterns/README.md)\n\n%s\n\nIf an indexed pattern is relevant to this spec's domain, read the pattern file under .spec/patterns/ when your environment permits, and align the spec's requirements and design with it — cite the pattern or flag the conflict rather than contradicting it silently.\n\n", index)
	}
	coverageRules := ""
	if refinesCoverage(cfg, s) {
		context += refineFileInventory(st.Root)
		coverageRules = coverageRefineInstructions
	}
	// Pin the prompt to the effective template's required sections so the
	// agent preserves repo-defined headings instead of drifting back to the
	// built-in format (TASK-035).
	sections := "none"
	if required := repo.RequiredSectionsFor(st.Root, s.Type()); len(required) > 0 {
		sections = strings.Join(required, ", ")
	}
	return fmt.Sprintf(repo.RefinePromptFmt, s.Type(), s.ID(), s.Title(), s.Body, sections, s.Type(), coverageRules, context)
}
