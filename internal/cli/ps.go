package cli

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
)

// JSONPsLastRun is the most recent apply run shown per in-flight spec.
type JSONPsLastRun struct {
	ID          string `json:"id"`
	Agent       string `json:"agent"`
	Model       string `json:"model,omitempty"`
	FinishedAt  string `json:"finished_at"`
	OK          bool   `json:"ok"`
	Disposition string `json:"disposition"`
	Worktree    bool   `json:"worktree"`
}

// JSONPsSpec is one in-flight spec in the `spec ps --json` projection.
type JSONPsSpec struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Status  string         `json:"status"`
	Title   string         `json:"title"`
	LastRun *JSONPsLastRun `json:"last_apply,omitempty"`
}

// PsJSON is the `spec ps --json` envelope.
type PsJSON struct {
	Repository string       `json:"repository"`
	InFlight   []JSONPsSpec `json:"in_flight"`
}

// Ps lists specs still in flight — the queue, not the dashboard (FEAT-035),
// with the most recent apply-journal run per in-flight spec (FEAT-104).
func Ps(st spec.Store, cfg config.Config, out, errOut io.Writer, args []string) error {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		default:
			return fmt.Errorf("unknown flag %s (usage: spec ps [--json])", arg)
		}
	}
	flight := InFlightSpecs(st, cfg)
	lastRuns := LastJournalByTarget(st.Root)
	if asJSON {
		return writeJSON(out, BuildPsJSON(st, flight, lastRuns))
	}
	fmt.Fprintf(out, "Repository: %s\n", st.Root)
	if len(flight) == 0 {
		fmt.Fprintln(out, "\nIn flight: none")
		return nil
	}
	fmt.Fprintf(out, "\nIn flight: %d\n", len(flight))
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, s := range flight {
		line := fmt.Sprintf("  %s\t%s\t%s\t%s", s.ID(), s.Type(), s.Status(), s.Title())
		if e, ok := lastRuns[s.ID()]; ok {
			state := "ok"
			if !e.OK {
				state = "failed"
			}
			line += fmt.Sprintf("\tlast apply %s (%s)", e.FinishedAt, state)
		}
		fmt.Fprintln(w, line)
	}
	return w.Flush()
}

// LastJournalByTarget returns the newest journal entry per target id.
func LastJournalByTarget(root string) map[string]agent.JournalEntry {
	out := map[string]agent.JournalEntry{}
	for _, e := range agent.ReadJournal(root) { // newest first
		if _, ok := out[e.Target]; !ok {
			out[e.Target] = e
		}
	}
	return out
}

// InFlightSpecs returns non-idea, non-archived specs whose status is neither
// done nor settled, sorted by configured status order then id. Accepted
// features and tasks are in flight until implemented. Other types are settled
// once accepted for queue purposes.
func InFlightSpecs(st spec.Store, cfg config.Config) []spec.Spec {
	var flight []spec.Spec
	for _, s := range st.Specs() {
		if s.Archived || s.IsIdea() || s.IsDeferred() {
			continue
		}
		if cfg.IsDone(s.Status()) || s.Status() == "implemented" {
			continue
		}
		if s.Type() != "feature" && s.Type() != "task" && s.Status() == "accepted" {
			continue
		}
		flight = append(flight, s)
	}
	order := map[string]int{}
	for i, status := range cfg.Statuses {
		order[status] = i
	}
	sort.Slice(flight, func(i, j int) bool {
		oi, ok := order[flight[i].Status()]
		if !ok {
			oi = len(cfg.Statuses)
		}
		oj, ok := order[flight[j].Status()]
		if !ok {
			oj = len(cfg.Statuses)
		}
		if oi != oj {
			return oi < oj
		}
		return flight[i].ID() < flight[j].ID()
	})
	return flight
}

// BuildPsJSON builds the `spec ps --json` projection.
func BuildPsJSON(st spec.Store, flight []spec.Spec, lastRuns map[string]agent.JournalEntry) PsJSON {
	res := PsJSON{Repository: st.Root, InFlight: []JSONPsSpec{}}
	for _, s := range flight {
		item := JSONPsSpec{ID: s.ID(), Type: s.Type(), Status: s.Status(), Title: s.Title()}
		if e, ok := lastRuns[s.ID()]; ok {
			item.LastRun = &JSONPsLastRun{
				ID: e.ID, Agent: e.Agent, Model: e.Model, FinishedAt: e.FinishedAt,
				OK: e.OK, Disposition: e.Disposition, Worktree: e.Worktree,
			}
		}
		res.InFlight = append(res.InFlight, item)
	}
	return res
}
