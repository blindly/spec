package cmdspec

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/cli"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

// triageInteractive is a var so tests can drive the interactive loop.
var triageInteractive = func() bool { return cli.StdinIsTerminal() }

const (
	triageSimilarityThreshold = 0.4
	triageMinSharedTokens     = 3
)

var triageTokenPattern = regexp.MustCompile(`[a-z0-9]+`)

var triageStopwords = func() map[string]bool {
	words := `a an and are as at be been but by can could do does for from had has have
how i if in into is it its just like may more most much must my no not of on or our
out over should so some such than that the their them then there these they this to
too up us was we were what when where which who why will with would you your`
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}()

func triageTokens(text string) map[string]bool {
	lower := strings.ToLower(text)
	out := map[string]bool{}
	for _, tok := range triageTokenPattern.FindAllString(lower, -1) {
		if len(tok) < 3 || triageStopwords[tok] {
			continue
		}
		out[tok] = true
	}
	return out
}

// triageSimilarity returns Jaccard similarity and shared-token count.
func triageSimilarity(a, b map[string]bool) (float64, int) {
	if len(a) == 0 || len(b) == 0 {
		return 0, 0
	}
	shared := 0
	for tok := range a {
		if b[tok] {
			shared++
		}
	}
	union := len(a) + len(b) - shared
	if union == 0 {
		return 0, shared
	}
	return float64(shared) / float64(union), shared
}

type triageMatch struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

// triageSimilarIdeas returns advisory overlaps for s among pool, strongest
// first, ties broken by ID.
func triageSimilarIdeas(s spec.Spec, pool []spec.Spec) []triageMatch {
	sTokens := triageTokens(s.Title() + " " + s.Body)
	var out []triageMatch
	for _, o := range pool {
		if o.ID() == s.ID() {
			continue
		}
		score, shared := triageSimilarity(sTokens, triageTokens(o.Title()+" "+o.Body))
		if shared >= triageMinSharedTokens && score >= triageSimilarityThreshold {
			out = append(out, triageMatch{ID: o.ID(), Score: round2(score)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func triageExcerpt(body string) string {
	var words []string
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "TODO") {
			continue
		}
		words = append(words, strings.Fields(t)...)
		if len(words) >= 30 {
			break
		}
	}
	if len(words) > 30 {
		words = words[:30]
	}
	return strings.Join(words, " ")
}

func triageIdeaSet(st spec.Store, ids []string, cfg config.Config) ([]spec.Spec, error) {
	var out []spec.Spec
	if len(ids) > 0 {
		for _, id := range ids {
			s := st.Get(id)
			if s == nil {
				return nil, fmt.Errorf("no spec with id %s", id)
			}
			if !s.IsIdea() {
				return nil, fmt.Errorf("%s is a %s, not an idea", id, s.Type())
			}
			if s.Archived {
				return nil, fmt.Errorf("%s is archived — run spec unarchive %s first", id, id)
			}
			out = append(out, *s)
		}
		return out, nil
	}
	valid := cmdskill.StringSet(cfg.IdeaStatuses)
	for _, s := range st.Specs() {
		if !s.IsIdea() || s.Archived || s.IsDeferred() || !valid[s.Status()] || s.Status() == repo.IdeaDiscarded {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// triagePool returns the ideas used for similarity hints: every active idea,
// plus any explicitly selected ones (which may be discarded or deferred).
func triagePool(st spec.Store, cfg config.Config, ideas []spec.Spec) []spec.Spec {
	seen := map[string]bool{}
	var pool []spec.Spec
	valid := cmdskill.StringSet(cfg.IdeaStatuses)
	for _, s := range st.Specs() {
		if !s.IsIdea() || s.Archived || s.IsDeferred() || !valid[s.Status()] || s.Status() == repo.IdeaDiscarded {
			continue
		}
		seen[s.ID()] = true
		pool = append(pool, s)
	}
	for _, s := range ideas {
		if !seen[s.ID()] {
			seen[s.ID()] = true
			pool = append(pool, s)
		}
	}
	return pool
}

type triageIdeaJSON struct {
	ID            string        `json:"id"`
	Status        string        `json:"status"`
	Title         string        `json:"title"`
	SuggestedType string        `json:"suggested_type,omitempty"`
	Path          string        `json:"path"`
	Similar       []triageMatch `json:"similar"`
}

type TriageJSON struct {
	Ideas         []triageIdeaJSON `json:"ideas"`
	SimilarGroups [][]string       `json:"similar_groups"`
}

// buildTriageJSON produces the deterministic read-only report.
func buildTriageJSON(st spec.Store, ideas, pool []spec.Spec) TriageJSON {
	res := TriageJSON{Ideas: []triageIdeaJSON{}, SimilarGroups: [][]string{}}
	groups := map[string]bool{}
	for _, s := range ideas {
		matches := triageSimilarIdeas(s, pool)
		if matches == nil {
			matches = []triageMatch{}
		}
		res.Ideas = append(res.Ideas, triageIdeaJSON{
			ID: s.ID(), Status: s.Status(), Title: s.Title(),
			SuggestedType: spec.MetaGet(s.Meta, "suggested_type", ""),
			Path:          repo.RelSlash(st.Root, s.Path), Similar: matches,
		})
		for _, m := range matches {
			a, b := s.ID(), m.ID
			if a > b {
				a, b = b, a
			}
			key := a + "\x00" + b
			if groups[key] {
				continue
			}
			groups[key] = true
			res.SimilarGroups = append(res.SimilarGroups, []string{a, b})
		}
	}
	sort.Slice(res.SimilarGroups, func(i, j int) bool {
		if res.SimilarGroups[i][0] != res.SimilarGroups[j][0] {
			return res.SimilarGroups[i][0] < res.SimilarGroups[j][0]
		}
		return res.SimilarGroups[i][1] < res.SimilarGroups[j][1]
	})
	return res
}

func cmdInboxTriage(in io.Reader, out, errOut io.Writer, args []string) error {
	asJSON, yes := false, false
	var ids []string
	for _, a := range args {
		switch {
		case a == "--json":
			asJSON = true
		case a == "--yes", a == "-y":
			yes = true
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			ids = append(ids, a)
		}
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	ideas, err := triageIdeaSet(st, ids, cfg)
	if err != nil {
		return err
	}
	pool := triagePool(st, cfg, ideas)
	if asJSON {
		return repo.WriteJSON(out, buildTriageJSON(st, ideas, pool))
	}
	if len(ideas) == 0 {
		fmt.Fprintln(out, "Inbox empty — nothing to triage.")
		return nil
	}
	if !triageInteractive() {
		return fmt.Errorf("spec inbox triage is interactive; use --json for a non-interactive report")
	}
	reader := bufio.NewReader(in)
	counts := map[string]int{}
	fmt.Fprintf(out, "Triaging %d idea(s). Skip with 's'; quit with 'q'.\n\n", len(ideas))
	for _, s := range ideas {
		matches := triageSimilarIdeas(s, pool)
		fmt.Fprintf(out, "%s  [%s]%s\n  %s\n", s.ID(), s.Status(), suggestedSuffix(s), s.Title())
		if ex := triageExcerpt(s.Body); ex != "" {
			fmt.Fprintf(out, "  %s\n", ex)
		}
		if len(matches) > 0 {
			var parts []string
			for _, m := range matches {
				parts = append(parts, fmt.Sprintf("%s (%.2f)", m.ID, m.Score))
			}
			fmt.Fprintf(out, "  similar: %s\n", strings.Join(parts, ", "))
		}
		if done, err := triageOne(st, reader, out, errOut, s, matches, yes, counts); err != nil {
			fmt.Fprintf(errOut, "%s: %v\n", s.ID(), err)
			continue
		} else if done {
			fmt.Fprintln(out, "\nStopped triage; remaining ideas left unchanged.")
			break
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "Triage summary: %d promoted, %d discarded, %d duplicate, %d skipped\n",
		counts["promoted"], counts["discarded"], counts["duplicate"], counts["skipped"])
	return nil
}

func suggestedSuffix(s spec.Spec) string {
	if t := spec.MetaGet(s.Meta, "suggested_type", ""); t != "" {
		return " → " + t
	}
	return ""
}

// triageOne prompts for one idea. done=true means the user quit.
func triageOne(st spec.Store, reader *bufio.Reader, out, errOut io.Writer, s spec.Spec, matches []triageMatch, yes bool, counts map[string]int) (bool, error) {
	force := s.Status() == repo.IdeaDiscarded
	for {
		fmt.Fprint(out, "[p]romote [d]iscard [m]ark duplicate [s]kip [q]uit > ")
		line, err := reader.ReadString('\n')
		choice := strings.ToLower(strings.TrimSpace(line))
		switch choice {
		case "q", "quit":
			return true, nil
		case "", "s", "skip":
			counts["skipped"]++
			return false, nil
		case "p", "promote":
			typ := spec.MetaGet(s.Meta, "suggested_type", "")
			if typ == "" {
				fmt.Fprint(out, "type [project|feature|task|adr]: ")
				ans, _ := reader.ReadString('\n')
				typ = strings.TrimSpace(ans)
			}
			if !repo.SpecTypes[typ] {
				fmt.Fprintf(out, "invalid type %q\n", typ)
				continue
			}
			if !yes && !confirmPrompt(reader, out, fmt.Sprintf("Promote %s to %s?", s.ID(), typ)) {
				continue
			}
			ns, err := PromoteIdea(st, s.ID(), typ, force)
			if err != nil {
				return false, err
			}
			counts["promoted"]++
			fmt.Fprintf(out, "Promoted %s → %s (%s)\n", s.ID(), ns.ID(), ns.Type())
			return false, nil
		case "d", "discard":
			if !yes && !confirmPrompt(reader, out, fmt.Sprintf("Discard %s?", s.ID())) {
				continue
			}
			if err := DiscardIdea(st, s.ID()); err != nil {
				return false, err
			}
			counts["discarded"]++
			fmt.Fprintf(out, "Discarded %s\n", s.ID())
			return false, nil
		case "m", "merge", "duplicate":
			if err := markDuplicate(st, reader, out, s, matches, yes); err != nil {
				fmt.Fprintf(out, "%s: %v\n", s.ID(), err)
				continue
			}
			counts["duplicate"]++
			return false, nil
		default:
			if err == io.EOF {
				return true, nil
			}
			fmt.Fprintln(out, "Choose p, d, m, s, or q.")
		}
	}
}

func confirmPrompt(reader *bufio.Reader, out io.Writer, question string) bool {
	fmt.Fprintf(out, "%s [y/N] ", question)
	ans, _ := reader.ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(ans))
	return a == "y" || a == "yes"
}

// markDuplicate closes an idea as a duplicate of another, leaving its notes as
// history and recording duplicate_of:.
func markDuplicate(st spec.Store, reader *bufio.Reader, out io.Writer, s spec.Spec, matches []triageMatch, yes bool) error {
	target := ""
	if len(matches) > 0 {
		target = matches[0].ID
	}
	fmt.Fprintf(out, "duplicate of [%s]: ", target)
	ans, _ := reader.ReadString('\n')
	if a := strings.TrimSpace(ans); a != "" {
		target = a
	}
	if target == "" {
		return fmt.Errorf("a duplicate needs a target idea id")
	}
	if target == s.ID() {
		return fmt.Errorf("an idea cannot duplicate itself")
	}
	t := st.Get(target)
	if t == nil || !t.IsIdea() {
		return fmt.Errorf("no idea with id %s", target)
	}
	if !yes && !confirmPrompt(reader, out, fmt.Sprintf("Mark %s as duplicate of %s?", s.ID(), target)) {
		return fmt.Errorf("not marked")
	}
	if err := repo.SetSpecMeta(&s, map[string][]string{
		"status":       {repo.IdeaDiscarded},
		"duplicate_of": {target},
	}); err != nil {
		return err
	}
	fmt.Fprintf(out, "Marked %s duplicate of %s\n", s.ID(), target)
	return nil
}
