package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	agentpkg "github.com/blindly/spec/internal/agent"
)

// applyJournalDir is re-exported for tests that build the journal path.
const applyJournalDir = agentpkg.JournalDir

type applyJournalEntry = agentpkg.JournalEntry

func applyJournalPath(root string) string { return agentpkg.JournalPath(root) }

func journalPromptHash(prompt string) string { return agentpkg.JournalPromptHash(prompt) }

func newJournalEntry(target, agent, model, promptHash string, start, end time.Time, worktree bool, worktreeDir string, changed []string, disposition string, ok bool, detail string) applyJournalEntry {
	return agentpkg.NewJournalEntry(target, agent, model, promptHash, start, end, worktree, worktreeDir, changed, disposition, ok, detail)
}

func writeApplyJournal(root string, entry applyJournalEntry) error {
	return agentpkg.WriteJournal(root, entry)
}

func readApplyJournal(root string) []applyJournalEntry { return agentpkg.ReadJournal(root) }

func recentApplyJournal(root string, n int) []applyJournalEntry {
	return agentpkg.RecentJournal(root, n)
}

func formatApplyJournal(entries []applyJournalEntry) string {
	return agentpkg.FormatJournal(entries)
}

func jsonApplyJournalEntries(entries []applyJournalEntry) []applyJournalEntry {
	return agentpkg.JSONJournalEntries(entries)
}

// recordApplyJournal builds and writes one entry; best-effort, so a
// journaling failure never affects the apply outcome. The prompt is hashed,
// never stored.
func recordApplyJournal(st Store, target, agentName, model, prompt string, start, end time.Time, worktree bool, worktreeDir string, changed []string, outcome string, ok bool) {
	entry := newJournalEntry(target, agentName, model, journalPromptHash(prompt), start, end, worktree, worktreeDir, changed, outcome, ok, "")
	_ = writeApplyJournal(st.Root, entry)
}

// cmdApplyLog renders the apply-run journal: recent entries newest first.
// Supports `--json` (ADR-006), `--limit N`, and an optional target id to
// filter. Read-only; it never touches git or the journal.
func cmdApplyLog(out io.Writer, args []string) error {
	st, err := mustStore()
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
	entries := readApplyJournal(st.Root)
	if target != "" {
		var filtered []applyJournalEntry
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
		return writeJSON(out, struct {
			Entries []applyJournalEntry `json:"entries"`
		}{Entries: jsonApplyJournalEntries(entries)})
	}
	if len(entries) == 0 {
		if target != "" {
			fmt.Fprintf(out, "No apply runs recorded for %s.\n", target)
			return nil
		}
		fmt.Fprint(out, formatApplyJournal(nil))
		return nil
	}
	fmt.Fprint(out, formatApplyJournal(entries))
	return nil
}
