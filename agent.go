package main

import (
	agentpkg "github.com/blindly/spec/internal/agent"
	"io"
)

type agent = agentpkg.Agent
type agentTimeoutError = agentpkg.TimeoutError

func adapterArgvWithStructuredOptions(s agentSettings, argv []string) ([]string, error) {
	return agentpkg.AdapterArgvWithStructuredOptions(s, argv)
}

var knownAdapters = agentpkg.KnownAdapters

func agentConfigured(cfg Config) bool { return agentpkg.Configured(cfg) }

func resolveAgent(cfg Config) (*agent, error) { return agentpkg.Resolve(cfg) }

func resolveAgentFor(cfg Config, class agentClass) (*agent, error) {
	return agentpkg.ResolveFor(cfg, class)
}

var adapterModelCatalogs = agentpkg.ModelCatalogs

func discoverAdapterModels(name string) ([]string, error) { return agentpkg.DiscoverModels(name) }

func parseAdapterModels(name, data string) []string { return agentpkg.ParseModels(name, data) }

func agentEnvironment(root string, grants []string) ([]string, error) {
	return agentpkg.Environment(root, grants, factsMap(loadSecretFacts(root)), unquote)
}

// wireAgentSecrets supplies secret facts to the packaged executor without
// making it depend on the repo's fact files.
func init() {
	agentpkg.SecretLoader = func(root string) map[string]string {
		return factsMap(loadSecretFacts(root))
	}
	agentpkg.PublicFacts = func(root string) []agentpkg.Fact {
		facts := loadFacts(root)
		out := make([]agentpkg.Fact, len(facts))
		for i, f := range facts {
			out[i] = agentpkg.Fact{Key: f.Key, Value: f.Value}
		}
		return out
	}
	agentpkg.SecretFactNames = func(root string) []string {
		var keys []string
		for _, f := range loadSecretFacts(root) {
			keys = append(keys, f.Key)
		}
		return keys
	}
	agentpkg.DueReminders = func(root string) []agentpkg.Reminder {
		due := dueReminders(root)
		out := make([]agentpkg.Reminder, len(due))
		for i, r := range due {
			out[i] = agentpkg.Reminder{ID: r.ID, Title: r.Title, Spec: r.Spec}
		}
		return out
	}
	agentpkg.Role = func(st Store) string {
		role, _ := roleFor(st, loadConfig(st.Root))
		return role
	}
}

// dumpAgentOutput writes captured agent output to w for diagnosing failures,
// truncated so a pathological response can't flood the terminal.
func dumpAgentOutput(w io.Writer, s string) {
	agentpkg.DumpOutput(w, s)
}

// bodyFromAgentOutput extracts a markdown body from agent output: strips any
// leading frontmatter block and surrounding code fences.
func bodyFromAgentOutput(out string) string {
	return agentpkg.Body(out)
}

// skillDocFromAgentOutput extracts a SKILL.md document — frontmatter block
// included — from agent output: drops narration before the opening --- and
// unwraps an outer code fence. Unlike bodyFromAgentOutput the frontmatter
// stays: a SKILL.md is the whole file, not just a body.
func skillDocFromAgentOutput(out string) string {
	return agentpkg.SkillDoc(out)
}

// extractTypeSuggestion strips the refine agent's SPEC-TYPE-SUGGESTION line
// from its output and returns the suggested type and reason. The suggestion
// is dropped when it names an unknown type or the spec's current type.
func extractTypeSuggestion(output, current string) (rest, suggested, reason string) {
	return agentpkg.ExtractTypeSuggestion(output, current, specTypes)
}

// readmeExcerpt returns the first ~maxBytes of the repo README, if any.
func readmeExcerpt(root string, maxBytes int) string {
	return agentpkg.ReadmeExcerpt(root, maxBytes)
}

// agentsExcerpt returns the repo's agent-instructions doc (AGENTS.md preferred,
// else CLAUDE.md) and the filename it came from.
func agentsExcerpt(root string) (string, string) {
	return agentpkg.AgentsExcerpt(root)
}

// findDoc returns the content and actual filename of the first non-empty file
// in root matching one of names, compared case-insensitively (README.MD,
// readme.md, … all match README.md). Earlier names take precedence.
func findDoc(root string, names ...string) (string, string) {
	return agentpkg.FindDoc(root, names...)
}

// repoContext summarizes the repository for prompt grounding. At most
// maxEntries objects are listed (<=0 means all); the rest collapse into a
// count so huge repos can't build an unbounded prompt.
func repoContext(st Store, maxEntries int) string {
	return agentpkg.RepoContext(st, maxEntries)
}

// applyPrompt builds the prompt used to implement a feature or task spec.
func applyPrompt(st Store, s Spec, verifyNote string) string {
	return applyPromptWithCompletion(st, s, verifyNote, "")
}

func applyPromptWithCompletion(st Store, s Spec, verifyNote, completion string) string {
	return agentpkg.ApplyPrompt(st, s, verifyNote, completion)
}

const (
	draftPromptFmt      = agentpkg.DraftPromptFmt
	bootstrapPromptFmt  = agentpkg.BootstrapPromptFmt
	applyPromptFmt      = agentpkg.ApplyPromptFmt
	taskApplyPromptFmt  = agentpkg.TaskApplyPromptFmt
	ideaRefinePromptFmt = agentpkg.IdeaRefinePromptFmt
	refinePromptFmt     = agentpkg.RefinePromptFmt
)
