package repo

import (
	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
)

func agentEnvironment(root string, grants []string) ([]string, error) {
	return agent.Environment(root, grants, FactsMap(LoadSecretFacts(root)), config.Unquote)
}

// wireAgentSecrets supplies secret facts to the packaged executor without
// making it depend on the repo's fact files.
func init() {
	agent.SecretLoader = func(root string) map[string]string {
		return FactsMap(LoadSecretFacts(root))
	}
	agent.PublicFacts = func(root string) []agent.Fact {
		facts := LoadFacts(root)
		out := make([]agent.Fact, len(facts))
		for i, f := range facts {
			out[i] = agent.Fact{Key: f.Key, Value: f.Value}
		}
		return out
	}
	agent.SecretFactNames = func(root string) []string {
		var keys []string
		for _, f := range LoadSecretFacts(root) {
			keys = append(keys, f.Key)
		}
		return keys
	}
	agent.DueReminders = func(root string) []agent.Reminder {
		due := DueReminders(root)
		out := make([]agent.Reminder, len(due))
		for i, r := range due {
			out[i] = agent.Reminder{ID: r.ID, Title: r.Title, Spec: r.Spec}
		}
		return out
	}
	agent.Role = func(st spec.Store) string {
		role, _ := RoleFor(st, config.LoadConfig(st.Root))
		return role
	}
}

// ExtractTypeSuggestion strips the refine agent's SPEC-TYPE-SUGGESTION line
// from its output and returns the suggested type and reason. The suggestion
// is dropped when it names an unknown type or the spec's current type.
func ExtractTypeSuggestion(output, current string) (rest, suggested, reason string) {
	return agent.ExtractTypeSuggestion(output, current, SpecTypes)
}

// RepoContext summarizes the repository for prompt grounding. At most
// maxEntries objects are listed (<=0 means all); the rest collapse into a
// count so huge repos can't build an unbounded prompt.
func RepoContext(st spec.Store, maxEntries int) string {
	return agent.RepoContext(st, maxEntries)
}

// ApplyPrompt builds the prompt used to implement a feature or task spec.
func ApplyPrompt(st spec.Store, s spec.Spec, verifyNote string) string {
	return ApplyPromptWithCompletion(st, s, verifyNote, "")
}

func ApplyPromptWithCompletion(st spec.Store, s spec.Spec, verifyNote, completion string) string {
	return agent.ApplyPrompt(st, s, verifyNote, completion)
}

const (
	DraftPromptFmt      = agent.DraftPromptFmt
	BootstrapPromptFmt  = agent.BootstrapPromptFmt
	applyPromptFmt      = agent.ApplyPromptFmt
	taskApplyPromptFmt  = agent.TaskApplyPromptFmt
	IdeaRefinePromptFmt = agent.IdeaRefinePromptFmt
	RefinePromptFmt     = agent.RefinePromptFmt
)
