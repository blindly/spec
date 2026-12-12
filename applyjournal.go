package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Apply run journal (FEAT-104). Every run of the configured agent records
// a durable, gitignored JSON entry under .spec/apply-journal/ so an
// interrupted or failed apply can be reconstructed later (spec ps / spec
// apply log). Prompts are never stored — only a SHA-256 hash — and paths
// are repository-relative. The journal is debug history, not a queue: it
// does not resume work, and writing it is best-effort so a journal failure
// never changes an apply outcome.

const applyJournalDir = "apply-journal"

// applyJournalEntry is one recorded apply run. Times are RFC3339 UTC; file
// paths are repository-relative slash paths.
type applyJournalEntry struct {
	ID          string   `json:"id"`
	Target      string   `json:"target"`
	Agent       string   `json:"agent"`
	Model       string   `json:"model,omitempty"`
	PromptHash  string   `json:"prompt_hash"`
	StartedAt   string   `json:"started_at"`
	FinishedAt  string   `json:"finished_at"`
	DurationSec int      `json:"duration_seconds"`
	Worktree    bool     `json:"worktree"`
	WorktreeDir string   `json:"worktree_dir,omitempty"`
	Changed     []string `json:"changed_files"`
	Verify      string   `json:"verify,omitempty"`
	Disposition string   `json:"disposition"`
	OK          bool     `json:"ok"`
	Detail      string   `json:"detail,omitempty"`
}

func applyJournalPath(root string) string {
	return filepath.Join(root, configDir, applyJournalDir)
}

// journalPromptHash returns the SHA-256 hex digest of a prompt. Only the
// digest is stored, so secrets or code quoted in the prompt never land in
// the journal.
func journalPromptHash(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// newJournalEntry assembles an entry from a finished run. changed files are
// normalized to slash paths; nil becomes an empty list for JSON stability.
func newJournalEntry(target, agent, model, promptHash string, start, end time.Time, worktree bool, worktreeDir string, changed []string, disposition string, ok bool, detail string) applyJournalEntry {
	files := make([]string, 0, len(changed))
	for _, f := range changed {
		files = append(files, filepath.ToSlash(f))
	}
	sort.Strings(files)
	entry := applyJournalEntry{
		ID:          start.UTC().Format("20060102T150405Z") + "-" + target,
		Target:      target,
		Agent:       agent,
		Model:       model,
		PromptHash:  promptHash,
		StartedAt:   start.UTC().Format(time.RFC3339),
		FinishedAt:  end.UTC().Format(time.RFC3339),
		DurationSec: int(end.Sub(start).Seconds()),
		Worktree:    worktree,
		WorktreeDir: worktreeDir,
		Changed:     files,
		Disposition: disposition,
		OK:          ok,
		Detail:      detail,
	}
	return entry
}

// writeApplyJournal records one entry; best-effort. The journal dir is
// self-ignoring (like .spec/tmp), so it never dirties git status even
// though it lives under the tracked .spec/ tree.
func writeApplyJournal(root string, entry applyJournalEntry) error {
	dir := applyJournalPath(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); os.IsNotExist(err) {
		if err := writeFileAtomic(ignore, []byte("*\n"), 0o644); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, entry.ID+".json")
	return writeFileAtomic(path, append(data, '\n'), 0o600)
}

// recordApplyJournal builds and writes one entry; best-effort, so a
// journaling failure never affects the apply outcome. The prompt is
// hashed, never stored.
func recordApplyJournal(st Store, target, agentName, model, prompt string, start, end time.Time, worktree bool, worktreeDir string, changed []string, outcome string, ok bool) {
	entry := newJournalEntry(target, agentName, model, journalPromptHash(prompt), start, end, worktree, worktreeDir, changed, outcome, ok, "")
	_ = writeApplyJournal(st.Root, entry)
}

// readApplyJournal loads every entry, newest first. Malformed or partial
// files are skipped rather than failing the reader, so a crashed write
// never hides the rest of the history.
func readApplyJournal(root string) []applyJournalEntry {
	dir := applyJournalPath(root)
	names, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []applyJournalEntry
	for _, de := range names {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			continue
		}
		var e applyJournalEntry
		if err := json.Unmarshal(data, &e); err != nil || e.ID == "" {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

// recentApplyJournal returns the most recent n entries (0 = all).
func recentApplyJournal(root string, n int) []applyJournalEntry {
	all := readApplyJournal(root)
	if n > 0 && len(all) > n {
		return all[:n]
	}
	return all
}

// formatApplyJournal renders entries for the CLI. Compact columns keep the
// history scannable; detail is only shown when an entry carries it.
func formatApplyJournal(entries []applyJournalEntry) string {
	if len(entries) == 0 {
		return "No apply runs recorded (the journal fills as `spec apply` runs).\n"
	}
	var b strings.Builder
	for _, e := range entries {
		state := "ok"
		if !e.OK {
			state = "failed"
		}
		fmt.Fprintf(&b, "%s  %-10s %-10s %s", e.ID, e.Target, e.Agent, state)
		if e.Model != "" {
			fmt.Fprintf(&b, " (%s)", e.Model)
		}
		wt := ""
		if e.Worktree {
			wt = " [worktree]"
		}
		fmt.Fprintf(&b, "  %ds%s\n", e.DurationSec, wt)
		fmt.Fprintf(&b, "    %s\n", e.Disposition)
		if len(e.Changed) > 0 {
			fmt.Fprintf(&b, "    changed: %s\n", strings.Join(e.Changed, ", "))
		}
		if e.Detail != "" {
			fmt.Fprintf(&b, "    %s\n", e.Detail)
		}
	}
	return b.String()
}

// jsonApplyJournalEntry is the machine-readable projection (ADR-006): it
// mirrors the stored entry but always emits list fields as arrays.
func jsonApplyJournalEntries(entries []applyJournalEntry) []applyJournalEntry {
	if entries == nil {
		return []applyJournalEntry{}
	}
	for i := range entries {
		if entries[i].Changed == nil {
			entries[i].Changed = []string{}
		}
	}
	return entries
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
