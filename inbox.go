package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"
)

// Ideas are untyped inbox entries (type idea, specs/inbox/, IDEA-xxx) with
// their own lifecycle: new → refined, or discarded. Promoting an idea turns
// it into a real spec and deletes the idea file.

const (
	ideaRefined   = "refined"
	ideaDiscarded = "discarded"
	ideaTodo      = "TODO: what's the idea?"
)

func getIdea(st Store, id string) (*Spec, error) {
	s := st.Get(id)
	if s == nil {
		return nil, fmt.Errorf("no spec with id %s", id)
	}
	if !s.IsIdea() {
		return nil, fmt.Errorf("%s is a %s, not an idea", id, s.Type())
	}
	return s, nil
}

// setSpecMeta rewrites a spec's frontmatter keys (nil value deletes).
func setSpecMeta(s *Spec, kv map[string][]string) error {
	meta := map[string][]string{}
	for k, v := range s.Meta {
		meta[k] = v
	}
	for k, v := range kv {
		if v == nil {
			delete(meta, k)
		} else {
			meta[k] = v
		}
	}
	if err := writeFileAtomic(s.Path, []byte(dumpFrontmatter(meta, s.Body)), 0o644); err != nil {
		return err
	}
	s.Meta = meta
	return nil
}

func discardIdea(st Store, id string) error {
	s, err := getIdea(st, id)
	if err != nil {
		return err
	}
	return setSpecMeta(s, map[string][]string{"status": {ideaDiscarded}})
}

// ideaNotes extracts an idea's content for carrying into a promoted spec:
// the title heading, the "## Notes" heading, and the template TODO are
// dropped, and remaining headings are demoted one level so they nest under
// the target section instead of clashing with the template's sections.
func ideaNotes(body string) string {
	var out []string
	titleSeen := false
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case !titleSeen && strings.HasPrefix(t, "# "):
			titleSeen = true
			continue
		case strings.EqualFold(t, "## Notes"), t == ideaTodo:
			continue
		case strings.HasPrefix(t, "#"):
			line = "#" + line
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// fillFirstSection puts notes into a template's first "## " section,
// optionally replacing its TODO placeholder line.
func fillFirstSection(tmpl, notes string, replaceTODO bool) string {
	lines := strings.Split(tmpl, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		if !replaceTODO {
			lines[i] += "\n\n" + notes + "\n"
			return strings.Join(lines, "\n")
		}
		for j := i + 1; j < len(lines) && !strings.HasPrefix(lines[j], "## "); j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), "TODO") {
				lines[j] = notes
				return strings.Join(lines, "\n")
			}
		}
		rest := append([]string{"", notes}, lines[i+1:]...)
		return strings.Join(append(lines[:i+1], rest...), "\n")
	}
	if !replaceTODO {
		return strings.TrimRight(tmpl, "\r\n") + "\n\n" + notes + "\n"
	}
	return tmpl + "\n" + notes + "\n"
}

// promoteIdea turns an idea into a spec of type typ (or its suggested_type
// when typ is empty), rewrites depends_on references, and deletes the idea.
func promoteIdea(st Store, id, typ string, force bool) (Spec, error) {
	s, err := getIdea(st, id)
	if err != nil {
		return Spec{}, err
	}
	if s.Archived {
		return Spec{}, fmt.Errorf("%s is archived — run spec unarchive %s first", id, id)
	}
	if s.Status() == ideaDiscarded && !force {
		return Spec{}, fmt.Errorf("%s is discarded (use --force to promote anyway)", id)
	}
	if typ == "" {
		if typ = metaGet(s.Meta, "suggested_type", ""); typ == "" {
			return Spec{}, fmt.Errorf("%s has no suggested type — pass one: spec promote %s <project|feature|task|adr>", id, id)
		}
	}
	if !specTypes[typ] {
		return Spec{}, fmt.Errorf("can't promote to %q (want project|feature|task|adr)", typ)
	}
	body, custom, err := specTemplate(st.Root, typ, s.Title())
	if err != nil {
		return Spec{}, err
	}
	if notes := ideaNotes(s.Body); notes != "" {
		body = fillFirstSection(body, notes, !custom)
	}
	extra := map[string][]string{"promoted_from": {s.ID()}}
	if deps := s.Field("depends_on"); len(deps) > 0 {
		extra["depends_on"] = deps
	}
	ns, err := st.Create(typ, s.Title(), body, extra)
	if err != nil {
		return Spec{}, err
	}
	for _, o := range st.Specs() {
		if o.ID() == s.ID() || o.ID() == ns.ID() {
			continue
		}
		deps, changed := o.Field("depends_on"), false
		for i, d := range deps {
			if d == s.ID() {
				deps[i], changed = ns.ID(), true
			}
		}
		if changed {
			if err := writeFileAtomic(o.Path, []byte(dumpFrontmatter(o.Meta, o.Body)), 0o644); err != nil {
				return ns, fmt.Errorf("created %s, but updating depends_on in %s failed: %w", ns.ID(), o.ID(), err)
			}
		}
	}
	if err := os.Remove(s.Path); err != nil {
		return ns, fmt.Errorf("created %s, but deleting %s failed: %w", ns.ID(), s.ID(), err)
	}
	return ns, nil
}

var (
	adrSignals     = []string{"instead of", "chose", "choose", "alternative", " vs ", " vs.", "versus", "should we", "trade-off", "tradeoff", "decide", "decision"}
	taskSignal     = regexp.MustCompile(`\b(bugs?|fix(?:es|ing)?|regressions?|investigat(?:e|ion)|refactor(?:ing)?|migrat(?:e|ion)|upgrades?|chores?|cleanups?|clean up)\b`)
	featureSignals = []string{"- [ ]", "- [x]", " should ", " must ", "users can", "add support", "allow "}
)

// suggestTypeHeuristic is the offline fallback for refining an idea: it
// looks for decisions, new behavior, and maintenance work. No clear
// winner → no suggestion.
func suggestTypeHeuristic(body string) (typ, reason string) {
	text := " " + strings.ToLower(strings.ReplaceAll(body, ideaTodo, "")) + " "
	hits := func(signals []string) (n int, found []string) {
		for _, sig := range signals {
			if c := strings.Count(text, sig); c > 0 {
				n += c
				found = append(found, strings.TrimSpace(sig))
			}
		}
		return n, found
	}
	adrN, adrFound := hits(adrSignals)
	featN, featFound := hits(featureSignals)
	featN -= strings.Count(text, "should we") // "should we…?" is a decision, not a requirement
	switch {
	case adrN > featN:
		return "adr", "heuristic: mentions " + strings.Join(adrFound, ", ")
	case taskSignal.MatchString(text) && !strings.Contains(text, "users can") &&
		!strings.Contains(text, "add support") && !strings.Contains(text, "allow "):
		return "task", "heuristic: mentions " + taskSignal.FindString(text)
	case featN > adrN:
		return "feature", "heuristic: mentions " + strings.Join(featFound, ", ")
	}
	return "", ""
}

// refineIdea refines an idea's notes via the agent (or, with no agent, only
// suggests a type heuristically), records suggested_type/suggested_reason,
// and moves new → refined.
func refineIdea(out, errOut io.Writer, st Store, cfg Config, ag *agent, s *Spec, force bool) error {
	if s.Archived {
		return fmt.Errorf("%s is archived — run spec unarchive %s first", s.ID(), s.ID())
	}
	if s.Status() == ideaDiscarded && !force {
		return fmt.Errorf("%s is discarded (use --force to refine anyway)", s.ID())
	}
	update := map[string][]string{}
	var suggested, reason string
	if ag == nil {
		suggested, reason = suggestTypeHeuristic(s.Body)
		if suggested == "" {
			fmt.Fprintln(out, "No agent configured and the heuristic found no clear type signal — set agent/agent_cmd in .spec/config.yml for a real refine.")
			return nil
		}
	} else {
		prompt := fmt.Sprintf(ideaRefinePromptFmt, s.ID(), s.Title(), s.Body, repoContext(st, 50))
		fmt.Fprintf(out, "Refining %s via %s…\n", s.ID(), ag.Name)
		output, err := ag.Run(prompt, st.Root, cfg.AgentTimeout)
		if err != nil {
			return err
		}
		output, suggested, reason = extractTypeSuggestion(output, s.Type())
		body := bodyFromAgentOutput(output)
		if !strings.Contains(body, "# ") {
			dumpAgentOutput(errOut, output)
			return fmt.Errorf("agent returned no markdown body — idea left unchanged")
		}
		s.Body = body
		if s.Status() == "new" {
			update["status"] = []string{ideaRefined}
		}
	}
	if suggested != "" {
		update["suggested_type"] = []string{suggested}
		update["suggested_reason"] = []string{reason}
	}
	if err := setSpecMeta(s, update); err != nil {
		return err
	}
	if ag != nil {
		fmt.Fprintln(out, "Refined", s.Path, "via", ag.Name)
	}
	if suggested == "" {
		fmt.Fprintln(out, "No type suggestion from agent"+previousSuggestion(s))
		return nil
	}
	fmt.Fprintf(out, "Suggested: %s — %s\n", suggested, reason)
	fmt.Fprintf(out, "To promote: spec promote %s %s\n", s.ID(), suggested)
	return nil
}

func previousSuggestion(s *Spec) string {
	if t := metaGet(s.Meta, "suggested_type", ""); t != "" {
		return " (kept earlier suggestion: " + t + ")"
	}
	return ""
}

func reportPromote(out io.Writer, ideaID string, ns Spec) {
	fmt.Fprintf(out, "Promoted %s → %s (%s)\nCreated %s — fill in its sections: spec edit %s\n",
		ideaID, ns.ID(), ns.Type(), ns.Path, ns.ID())
}

// cmdInbox lists ideas like spec ls lists specs: discarded and archived
// ideas are hidden unless --all (the web inbox's "?all=1" toggle matches).
// A "→ <type>" column appears when refine recorded a suggested_type.
func cmdInbox(in io.Reader, out, errOut io.Writer, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "refine":
			if len(args) != 1 {
				return fmt.Errorf("usage: spec inbox refine")
			}
			return cmdInboxRefine(out, errOut)
		case "triage":
			return cmdInboxTriage(in, out, errOut, args[1:])
		}
	}
	var all, paths, asJSON bool
	for _, a := range args {
		switch a {
		case "cleanup":
			return cmdInboxCleanup(out, errOut)
		case "--all", "-a":
			all = true
		case "--paths":
			paths = true
		case "--json":
			asJSON = true
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	if asJSON {
		return writeJSON(out, buildInboxJSON(st, cfg, all))
	}
	valid := stringSet(cfg.IdeaStatuses)
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	shown, debris := 0, 0
	for _, s := range st.Specs() {
		if !s.IsIdea() || (!all && (s.Archived || s.Status() == ideaDiscarded)) {
			continue
		}
		if metaGet(s.Meta, "promoted_to", "") != "" || !valid[s.Status()] {
			debris++
		}
		shown++
		rel, err := filepath.Rel(st.Root, s.Path)
		if err != nil {
			rel = s.Path
		}
		rel = filepath.ToSlash(rel)
		if paths {
			fmt.Fprintln(w, rel)
			continue
		}
		note, suggested := "", ""
		if s.Archived {
			note = " (archived)"
		}
		if s.IsDeferred() {
			note += " (deferred)"
		}
		if t := metaGet(s.Meta, "suggested_type", ""); t != "" {
			suggested = "→ " + t
		}
		fmt.Fprintf(w, "%s\t%s%s\t%s\t%s\t%s\n", s.ID(), s.Status(), note, suggested, s.Title(), rel)
	}
	if shown == 0 {
		fmt.Fprintln(errOut, "Inbox empty — capture an idea with spec idea <title>.")
		return nil
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if debris > 0 {
		fmt.Fprintf(errOut, "%d idea(s) are promotion debris — run spec inbox cleanup\n", debris)
	}
	return nil
}

type inboxRefineFailure struct {
	id, reason string
}

// cmdInboxRefine batch-refines raw active inbox ideas in ID order. Refined
// ideas are skipped; discarded, archived, and deferred ideas are excluded.
// One bad refinement does not stop the remaining ideas.
func cmdInboxRefine(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	valid := stringSet(cfg.IdeaStatuses)
	var eligible []Spec
	var skipped []string
	for _, s := range st.Specs() {
		if !s.IsIdea() || s.Archived || s.IsDeferred() || !valid[s.Status()] || s.Status() == ideaDiscarded {
			continue
		}
		if s.Status() == ideaRefined {
			skipped = append(skipped, s.ID())
			continue
		}
		eligible = append(eligible, s)
	}
	if len(eligible) == 0 {
		fmt.Fprintln(out, "No inbox ideas need refinement.")
		printInboxRefineSummary(out, nil, skipped, nil)
		return nil
	}
	ag, err := resolveAgentFor(cfg, designAgent)
	if err != nil {
		return err
	}
	if ag == nil {
		return fmt.Errorf("inbox refine requires an LLM agent (none configured; set design_agent/design_agent_cmd or agent/agent_cmd in .spec/config.yml)")
	}
	var refined []string
	var failed []inboxRefineFailure
	for i := range eligible {
		s := eligible[i]
		fmt.Fprintf(out, "Inbox refine: attempting %s\n", s.ID())
		if err := refineIdea(out, errOut, st, cfg, ag, &s, false); err != nil {
			failed = append(failed, inboxRefineFailure{s.ID(), err.Error()})
			fmt.Fprintf(out, "%s: refinement failed\n", s.ID())
			continue
		}
		refined = append(refined, s.ID())
	}
	printInboxRefineSummary(out, refined, skipped, failed)
	if len(failed) > 0 {
		return fmt.Errorf("%d inbox idea(s) failed refinement", len(failed))
	}
	return nil
}

func printInboxRefineSummary(out io.Writer, refined, skipped []string, failed []inboxRefineFailure) {
	fmt.Fprintf(out, "Inbox refine summary: %d refined, %d skipped, %d failed\n", len(refined), len(skipped), len(failed))
	if len(refined) > 0 {
		fmt.Fprintf(out, "Refined: %s\n", strings.Join(refined, ", "))
	}
	if len(skipped) > 0 {
		fmt.Fprintf(out, "Skipped (already refined): %s\n", strings.Join(skipped, ", "))
	}
	for _, f := range failed {
		fmt.Fprintf(out, "Failed: %s — %s\n", f.id, strings.ReplaceAll(f.reason, "\n", "; "))
	}
}

// cmdInboxCleanup removes promotion debris: idea files that were hand-marked
// (promoted_to: set, or a status outside idea_statuses) instead of going
// through spec promote — validate flags them. When promoted_to names a spec
// that exists, the target gets promoted_from backfilled when missing and the
// idea is deleted — what promote would have done. A promoted_to pointing at
// nothing, or an invalid status with no promoted_to, is reported and left
// for the user to decide.
func cmdInboxCleanup(out, errOut io.Writer) error {
	st, err := mustStore()
	if err != nil {
		return err
	}
	cfg := loadConfig(st.Root)
	valid := stringSet(cfg.IdeaStatuses)
	cleaned, skipped := 0, 0
	for _, s := range st.Specs() {
		if !s.IsIdea() || s.Archived {
			continue
		}
		to := metaGet(s.Meta, "promoted_to", "")
		if to == "" {
			if valid[s.Status()] {
				continue // a live idea
			}
			fmt.Fprintf(errOut, "%s: status %q is not a valid idea status and no promoted_to: is set — decide: spec discard %s, or fix by hand\n", s.ID(), s.Status(), s.ID())
			skipped++
			continue
		}
		target := st.Get(to)
		if target == nil {
			fmt.Fprintf(errOut, "%s: promoted_to %s but no such spec — left in place\n", s.ID(), to)
			skipped++
			continue
		}
		if metaGet(target.Meta, "promoted_from", "") == "" {
			if err := setSpecMeta(target, map[string][]string{"promoted_from": {s.ID()}}); err != nil {
				return err
			}
		}
		if deps := s.Field("depends_on"); len(deps) > 0 {
			fmt.Fprintf(errOut, "note: %s had depends_on %v — merge into %s manually if needed\n", s.ID(), deps, to)
		}
		if err := os.Remove(s.Path); err != nil {
			return err
		}
		fmt.Fprintf(out, "Cleaned %s (promoted_to %s)\n", s.ID(), to)
		cleaned++
	}
	if cleaned+skipped == 0 {
		fmt.Fprintln(out, "Inbox clean — no promotion debris.")
	}
	return nil
}

func cmdDiscard(out io.Writer, ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("usage: spec discard <IDEA-id>...")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := discardIdea(st, id); err != nil {
			return err
		}
		fmt.Fprintf(out, "Discarded %s\n", id)
	}
	return nil
}

func cmdPromote(out io.Writer, args []string) error {
	var pos []string
	force := false
	for _, a := range args {
		switch {
		case a == "--force":
			force = true
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 1 || len(pos) > 2 {
		return fmt.Errorf("usage: spec promote <IDEA-id> [project|feature|task|adr] [--force]")
	}
	typ := ""
	if len(pos) == 2 {
		typ = pos[1]
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	ns, err := promoteIdea(st, pos[0], typ, force)
	if err != nil {
		return err
	}
	reportPromote(out, pos[0], ns)
	return nil
}

// specNotes extracts a spec's content for carrying into a demoted idea —
// the inverse of ideaNotes: the title heading drops and remaining
// headings demote one level so they nest under the idea's "## Notes".
func specNotes(body string) string {
	var out []string
	titleSeen := false
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case !titleSeen && strings.HasPrefix(t, "# "):
			titleSeen = true
			continue
		case strings.HasPrefix(t, "#"):
			line = "#" + line
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// demoteSpec turns a not-yet-real spec back into an inbox idea — the
// inverse of promoteIdea. Implemented specs refuse outright: they
// document code that exists (if the status is wrong, fix it). Done
// statuses (deprecated/rejected) refuse too — their path is spec archive.
// When the spec was itself promoted, its original IDEA id is restored if
// it's still free.
func demoteSpec(st Store, id string) (Spec, error) {
	s := st.Get(id)
	if s == nil {
		return Spec{}, fmt.Errorf("no spec with id %s", id)
	}
	if s.IsIdea() {
		return Spec{}, fmt.Errorf("%s is an idea — already in the inbox", id)
	}
	if s.Archived {
		return Spec{}, fmt.Errorf("%s is archived — run spec unarchive %s first", id, id)
	}
	if !specTypes[s.Type()] {
		return Spec{}, fmt.Errorf("can't demote %s (type %q — want project|feature|task|adr)", id, s.Type())
	}
	switch {
	case s.IsCompletedTask():
		return Spec{}, fmt.Errorf("%s is implemented — it records completed work; archive it with spec archive %s", id, id)
	case s.Status() == "implemented":
		return Spec{}, fmt.Errorf("%s is implemented — it documents code that exists; "+
			"if it was marked implemented in error, fix the status (spec edit %s)", id, id)
	default:
		done := false
		for _, d := range loadConfig(st.Root).DoneStatuses {
			done = done || s.Status() == d
		}
		if done {
			return Spec{}, fmt.Errorf("%s is %s — archive it instead: spec archive %s", id, s.Status(), id)
		}
	}

	ideaID := st.NextID("idea")
	if from := metaGet(s.Meta, "promoted_from", ""); strings.HasPrefix(from, "IDEA-") && st.Get(from) == nil {
		ideaID = from
	}
	meta := map[string][]string{
		"id":           {ideaID},
		"title":        {s.Title()},
		"type":         {"idea"},
		"status":       {ideaRefined},
		"created":      {time.Now().Format("2006-01-02")},
		"demoted_from": {s.ID()},
	}
	if deps := s.Field("depends_on"); len(deps) > 0 {
		meta["depends_on"] = deps
	}
	body := templateFor("idea", s.Title())
	if notes := specNotes(s.Body); notes != "" {
		body = fillFirstSection(body, notes, true)
	}
	dir := filepath.Join(st.SpecPath(), typeDir("idea"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Spec{}, err
	}
	path := filepath.Join(dir, ideaID+"-"+slugify(s.Title())+".md")
	if err := writeFileAtomic(path, []byte(dumpFrontmatter(meta, body)), 0o644); err != nil {
		return Spec{}, err
	}
	ns := Spec{Path: path, Meta: meta, Body: body}

	for _, o := range st.Specs() {
		if o.ID() == s.ID() || o.ID() == ns.ID() {
			continue
		}
		deps, changed := o.Field("depends_on"), false
		for i, d := range deps {
			if d == s.ID() {
				deps[i], changed = ns.ID(), true
			}
		}
		if changed {
			if err := writeFileAtomic(o.Path, []byte(dumpFrontmatter(o.Meta, o.Body)), 0o644); err != nil {
				return ns, fmt.Errorf("created %s, but updating depends_on in %s failed: %w", ns.ID(), o.ID(), err)
			}
		}
	}
	if err := os.Remove(s.Path); err != nil {
		return ns, fmt.Errorf("created %s, but deleting %s failed: %w", ns.ID(), s.ID(), err)
	}
	return ns, nil
}

func cmdDemote(out io.Writer, args []string) error {
	var pos []string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) < 1 {
		return fmt.Errorf("usage: spec demote <SPEC-id>...")
	}
	st, err := mustStore()
	if err != nil {
		return err
	}
	for _, id := range pos {
		ns, err := demoteSpec(st, id)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Demoted %s → %s (idea)\nCreated %s\n", id, ns.ID(), ns.Path)
	}
	return nil
}
