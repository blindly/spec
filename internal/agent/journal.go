package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/blindly/spec/internal/spec"
)

// Apply run journal (FEAT-104). Every run of the configured agent records a
// durable, gitignored JSON entry under .spec/apply-journal/ so an interrupted
// or failed apply can be reconstructed later (spec ps / spec apply log).
// Prompts are never stored — only a SHA-256 hash — and paths are
// repository-relative. The journal is debug history, not a queue: it does not
// resume work, and writing it is best-effort so a journal failure never
// changes an apply outcome.

// JournalDir is the journal directory name under the spec config dir.
const JournalDir = "apply-journal"

// JournalEntry is one recorded apply run. Times are RFC3339 UTC; file paths
// are repository-relative slash paths.
type JournalEntry struct {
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

// JournalPath is the journal directory for root.
func JournalPath(root string) string {
	return filepath.Join(root, ".spec", JournalDir)
}

// JournalPromptHash returns the SHA-256 hex digest of a prompt. Only the
// digest is stored, so secrets or code quoted in the prompt never land in
// the journal.
func JournalPromptHash(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// NewJournalEntry assembles an entry from a finished run. changed files are
// normalized to slash paths; nil becomes an empty list for JSON stability.
func NewJournalEntry(target, agent, model, promptHash string, start, end time.Time, worktree bool, worktreeDir string, changed []string, disposition string, ok bool, detail string) JournalEntry {
	files := make([]string, 0, len(changed))
	for _, f := range changed {
		files = append(files, filepath.ToSlash(f))
	}
	sort.Strings(files)
	return JournalEntry{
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
}

// WriteJournal records one entry; best-effort. The journal dir is
// self-ignoring (like .spec/tmp), so it never dirties git status even though
// it lives under the tracked .spec/ tree.
func WriteJournal(root string, entry JournalEntry) error {
	dir := JournalPath(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); os.IsNotExist(err) {
		if err := spec.WriteFileAtomic(ignore, []byte("*\n"), 0o644); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	return spec.WriteFileAtomic(filepath.Join(dir, entry.ID+".json"), append(data, '\n'), 0o600)
}

// ReadJournal loads every entry, newest first. Malformed or partial files are
// skipped rather than failing the reader, so a crashed write never hides the
// rest of the history.
func ReadJournal(root string) []JournalEntry {
	dir := JournalPath(root)
	names, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []JournalEntry
	for _, de := range names {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			continue
		}
		var e JournalEntry
		if err := json.Unmarshal(data, &e); err != nil || e.ID == "" {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

// RecentJournal returns the most recent n entries (0 = all).
func RecentJournal(root string, n int) []JournalEntry {
	all := ReadJournal(root)
	if n > 0 && len(all) > n {
		return all[:n]
	}
	return all
}

// FormatJournal renders entries for the CLI. Compact columns keep the history
// scannable; detail is only shown when an entry carries it.
func FormatJournal(entries []JournalEntry) string {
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

// JSONJournalEntries is the machine-readable projection (ADR-006): it mirrors
// the stored entries but always emits list fields as arrays.
func JSONJournalEntries(entries []JournalEntry) []JournalEntry {
	if entries == nil {
		return []JournalEntry{}
	}
	for i := range entries {
		if entries[i].Changed == nil {
			entries[i].Changed = []string{}
		}
	}
	return entries
}
