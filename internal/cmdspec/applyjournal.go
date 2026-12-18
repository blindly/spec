package cmdspec

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// recordApplyJournal builds and writes one entry; best-effort, so a
// journaling failure never affects the apply outcome. The prompt is hashed,
// never stored.
func recordApplyJournal(st spec.Store, target, agentName, model, prompt string, start, end time.Time, worktree bool, worktreeDir string, changed []string, outcome string, ok bool) {
	entry := agent.NewJournalEntry(target, agentName, model, agent.JournalPromptHash(prompt), start, end, worktree, worktreeDir, changed, outcome, ok, "")
	_ = agent.WriteJournal(st.Root, entry)
}

// cmdApplyLog renders the apply-run journal: recent entries newest first.
// Supports `--json` (ADR-006), `--limit N`, and an optional target id to
// filter. Read-only; it never touches git or the journal.
func cmdApplyLog(out io.Writer, args []string) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	limit := 20
	asJSON := false
	target := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			asJSON = true
		case arg == "--limit":
			i++
			if i >= len(args) {
				return fmt.Errorf("--limit requires a number")
			}
			if _, err := fmt.Sscanf(args[i], "%d", &limit); err != nil || limit < 0 {
				return fmt.Errorf("--limit requires a non-negative number")
			}
		case strings.HasPrefix(arg, "--limit="):
			if _, err := fmt.Sscanf(strings.TrimPrefix(arg, "--limit="), "%d", &limit); err != nil || limit < 0 {
				return fmt.Errorf("--limit requires a non-negative number")
			}
		case strings.HasPrefix(arg, "--"):
			return fmt.Errorf("unknown flag %s (usage: spec apply log [--json] [--limit N] [target])", arg)
		default:
			target = arg
		}
	}
	entries := agent.ReadJournal(st.Root)
	if target != "" {
		var filtered []agent.JournalEntry
		for _, e := range entries {
			if e.Target == target {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	if asJSON {
		return repo.WriteJSON(out, struct {
			Entries []agent.JournalEntry `json:"entries"`
		}{Entries: agent.JSONJournalEntries(entries)})
	}
	if len(entries) == 0 {
		if target != "" {
			fmt.Fprintf(out, "No apply runs recorded for %s.\n", target)
			return nil
		}
		fmt.Fprint(out, agent.FormatJournal(nil))
		return nil
	}
	fmt.Fprint(out, agent.FormatJournal(entries))
	return nil
}
