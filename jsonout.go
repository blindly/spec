package main

import (
	"encoding/json"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// Machine-readable output for read-only commands, following ADR-006:
// one JSON object per success, snake_case, deterministic ordering,
// repository-relative slash paths, and arrays (never null) for list fields.

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func relSlash(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	return filepath.ToSlash(rel)
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// --- ls ---

type jsonSpec struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Title    string `json:"title"`
	Path     string `json:"path"`
	Archived bool   `json:"archived"`
}

type lsJSON struct {
	All   bool       `json:"all"`
	Paths bool       `json:"paths"`
	Specs []jsonSpec `json:"specs"`
}

func buildLSJSON(st Store, all, paths bool) lsJSON {
	res := lsJSON{All: all, Paths: paths, Specs: []jsonSpec{}}
	for _, s := range st.Specs() {
		if s.IsIdea() || (s.Archived && !all) {
			continue
		}
		res.Specs = append(res.Specs, jsonSpec{
			ID:       s.ID(),
			Type:     s.Type(),
			Status:   s.Status(),
			Title:    s.Title(),
			Path:     relSlash(st.Root, s.Path),
			Archived: s.Archived,
		})
	}
	return res
}

// --- inbox ---

type jsonIdea struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	Title         string `json:"title"`
	Path          string `json:"path"`
	Archived      bool   `json:"archived"`
	SuggestedType string `json:"suggested_type,omitempty"`
	Debris        bool   `json:"debris"`
}

type inboxJSON struct {
	All         bool       `json:"all"`
	Ideas       []jsonIdea `json:"ideas"`
	DebrisCount int        `json:"debris_count"`
}

func buildInboxJSON(st Store, cfg Config, all bool) inboxJSON {
	res := inboxJSON{All: all, Ideas: []jsonIdea{}}
	valid := stringSet(cfg.IdeaStatuses)
	for _, s := range st.Specs() {
		if !s.IsIdea() || (!all && (s.Archived || s.Status() == ideaDiscarded)) {
			continue
		}
		debris := metaGet(s.Meta, "promoted_to", "") != "" || !valid[s.Status()]
		if debris {
			res.DebrisCount++
		}
		res.Ideas = append(res.Ideas, jsonIdea{
			ID:            s.ID(),
			Status:        s.Status(),
			Title:         s.Title(),
			Path:          relSlash(st.Root, s.Path),
			Archived:      s.Archived,
			SuggestedType: metaGet(s.Meta, "suggested_type", ""),
			Debris:        debris,
		})
	}
	return res
}

// --- drift ---

type jsonDriftCommit struct {
	SHA     string `json:"sha"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

type jsonDriftSpec struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	Status        string            `json:"status"`
	Files         []string          `json:"files"`
	ExplicitFiles []string          `json:"explicit_files"`
	InferredFiles []string          `json:"inferred_files"`
	Commits       []jsonDriftCommit `json:"commits"`
	Uncommitted   []string          `json:"uncommitted"`
}

type driftJSON struct {
	Git          bool            `json:"git"`
	Specs        []jsonDriftSpec `json:"specs"`
	CoverageGaps []jsonDriftSpec `json:"coverage_gaps"`
	Uncovered    []string        `json:"uncovered"`
}

func buildDriftJSON(g *gitRepo, stale, gaps []*driftInfo, uncovered []string) driftJSON {
	res := driftJSON{Git: g != nil, Specs: []jsonDriftSpec{}, CoverageGaps: []jsonDriftSpec{}, Uncovered: nonNilStrings(uncovered)}
	toJSON := func(d *driftInfo) jsonDriftSpec {
		commits := []jsonDriftCommit{}
		for _, c := range d.Commits {
			commits = append(commits, jsonDriftCommit{SHA: c.SHA, Date: c.Date, Subject: c.Subject})
		}
		return jsonDriftSpec{
			ID:            d.Spec.ID(),
			Title:         d.Spec.Title(),
			Status:        d.Spec.Status(),
			Files:         nonNilStrings(d.Files),
			ExplicitFiles: nonNilStrings(d.Files),
			InferredFiles: nonNilStrings(d.InferredFiles),
			Commits:       commits,
			Uncommitted:   nonNilStrings(d.Uncommitted),
		}
	}
	for _, d := range stale {
		res.Specs = append(res.Specs, toJSON(d))
	}
	for _, d := range gaps {
		res.CoverageGaps = append(res.CoverageGaps, toJSON(d))
	}
	return res
}

// --- roadmap ---

type jsonRoadmapSpec struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Type   string `json:"type"`
	Status string `json:"status"`
	Path   string `json:"path"`
}

type jsonRoadmapDep struct {
	ID        string `json:"id"`
	Title     string `json:"title,omitempty"`
	Type      string `json:"type,omitempty"`
	Status    string `json:"status"`
	Missing   bool   `json:"missing"`
	Satisfied bool   `json:"satisfied"`
	External  bool   `json:"external,omitempty"`
	Repo      string `json:"repo,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

type jsonBlocked struct {
	Spec     jsonRoadmapSpec  `json:"spec"`
	Blockers []jsonRoadmapDep `json:"blocked_by"`
}

type roadmapJSON struct {
	Mode    string             `json:"mode"`
	Ready   []jsonRoadmapSpec  `json:"ready"`
	Blocked []jsonBlocked      `json:"blocked"`
	Ideas   []jsonRoadmapSpec  `json:"ideas"`
	Groups  []jsonRoadmapGroup `json:"groups,omitempty"`
}

type jsonRoadmapGroup struct {
	Status string            `json:"status"`
	Specs  []jsonRoadmapSpec `json:"specs"`
}

func roadmapSpecJSON(st Store, s Spec) jsonRoadmapSpec {
	return jsonRoadmapSpec{ID: s.ID(), Title: s.Title(), Type: s.Type(), Status: s.Status(), Path: relSlash(st.Root, s.Path)}
}

func buildOperationalRoadmapJSON(st Store, cfg Config) roadmapJSON {
	rm := collectOperationalRoadmap(st, cfg)
	res := roadmapJSON{Mode: "operational", Ready: []jsonRoadmapSpec{}, Blocked: []jsonBlocked{}, Ideas: []jsonRoadmapSpec{}}
	for _, e := range rm.ready {
		res.Ready = append(res.Ready, roadmapSpecJSON(st, e.spec))
	}
	for _, e := range rm.blocked {
		b := jsonBlocked{Spec: roadmapSpecJSON(st, e.spec), Blockers: []jsonRoadmapDep{}}
		for _, d := range e.blockers {
			b.Blockers = append(b.Blockers, jsonRoadmapDep{
				ID: d.id, Title: d.title, Type: d.typ, Status: d.status, Missing: d.missing, Satisfied: d.satisfied,
				External: d.external, Repo: d.repoName, Detail: d.detail,
			})
		}
		res.Blocked = append(res.Blocked, b)
	}
	for _, s := range rm.ideas {
		res.Ideas = append(res.Ideas, roadmapSpecJSON(st, s))
	}
	return res
}

func buildInventoryRoadmapJSON(st Store, cfg Config) roadmapJSON {
	groups := map[string][]Spec{}
	for _, s := range st.Specs() {
		if s.IsIdea() || s.Archived || s.isCompletedTask() {
			continue
		}
		groups[s.Status()] = append(groups[s.Status()], s)
	}
	var order []string
	order = append(order, cfg.Statuses...)
	var extra []string
	for s := range groups {
		if !cfg.validStatus(s) {
			extra = append(extra, s)
		}
	}
	sort.Strings(extra)
	order = append(order, extra...)
	res := roadmapJSON{Mode: "inventory", Ready: []jsonRoadmapSpec{}, Blocked: []jsonBlocked{}, Ideas: []jsonRoadmapSpec{}, Groups: []jsonRoadmapGroup{}}
	for _, status := range order {
		items := groups[status]
		if len(items) == 0 {
			continue
		}
		g := jsonRoadmapGroup{Status: status, Specs: []jsonRoadmapSpec{}}
		for _, s := range items {
			g.Specs = append(g.Specs, roadmapSpecJSON(st, s))
		}
		res.Groups = append(res.Groups, g)
	}
	return res
}

// --- status ---

type jsonCounts struct {
	Managed   int `json:"managed"`
	Local     int `json:"local"`
	Available int `json:"available"`
	Stale     int `json:"stale"`
}

type jsonReminders struct {
	Total int      `json:"total"`
	Due   []string `json:"due"`
}

type jsonStatus struct {
	Repository   string          `json:"repository"`
	Role         string          `json:"role,omitempty"`
	Git          []string        `json:"git"`
	Skills       jsonCounts      `json:"skills"`
	SpecHooks    string          `json:"spec_hooks,omitempty"`
	Reminders    jsonReminders   `json:"reminders"`
	Inbox        map[string]int  `json:"inbox"`
	Specs        int             `json:"specs"`
	ByType       map[string]int  `json:"by_type"`
	ByStatus     map[string]int  `json:"by_status"`
	Archived     int             `json:"archived"`
	Requirements jsonReqCoverage `json:"requirements"`
	Dependencies int             `json:"dependencies"`
	Cycle        []string        `json:"cycle"`
	Agent        string          `json:"agent"`
}

type jsonReqCoverage struct {
	Covered int `json:"covered"`
	Total   int `json:"total"`
}

func buildStatusJSON(st Store, cfg Config) jsonStatus {
	specs := st.Specs()
	res := jsonStatus{
		Repository: st.Root,
		Git:        nonNilStrings(gitStatusLines(st.Root)),
		Inbox:      map[string]int{},
		ByType:     map[string]int{},
		ByStatus:   map[string]int{},
		Cycle:      []string{},
		Reminders:  jsonReminders{Due: []string{}},
	}
	if _, source := roleFor(st, cfg); source != "" {
		res.Role = source
	}

	ideas, archived := 0, 0
	for _, s := range specs {
		if s.Archived {
			archived++
			continue
		}
		if s.IsIdea() {
			ideas++
			res.Inbox[s.Status()]++
			continue
		}
		res.ByType[s.Type()]++
		res.ByStatus[s.Status()]++
	}
	res.Archived = archived
	res.Specs = len(specs) - ideas - archived

	local, managed, stale := 0, 0, 0
	targets := skillTargets(cfg)
	repoSet := stringSet(configFileSkills(repoConfigPath(st.Root)))
	globalSet := stringSet(configFileSkills(globalConfigPath()))
	var globalTargets []string
	for _, name := range skillNames(st, cfg) {
		src := resolveSkill(st, cfg, name)
		switch src.kind {
		case "repo":
			local++
		case "library", "built-in":
			managed++
		}
		if isDir(repoSkillDir(st.Root, name)) || repoSet[name] {
			stale += statusSkillTargetProblems(st.Root, targets, name, src)
		}
		if skillUsesGlobalTargets(st, repoSet, globalSet, name) {
			if globalTargets == nil {
				globalTargets = skillGlobalTargets()
			}
			stale += statusSkillTargetProblems(st.Root, globalTargets, name, resolveGlobalSkill(name))
		}
	}
	res.Skills = jsonCounts{Managed: managed, Local: local, Available: len(availableSkills(st, cfg)), Stale: stale}
	res.SpecHooks = specHooksSummary(st.Root)

	if rs := loadReminders(st.Root); len(rs) > 0 {
		res.Reminders.Total = len(rs)
		for _, r := range dueReminders(st.Root) {
			res.Reminders.Due = append(res.Reminders.Due, r.ID)
		}
	}

	defined := map[string]bool{}
	var order []string
	for _, s := range specs {
		if s.Type() != "project" {
			continue
		}
		for _, m := range reqPattern.FindAllString(s.Body, -1) {
			if !defined[m] {
				defined[m] = true
				order = append(order, m)
			}
		}
	}
	covered := 0
	for _, req := range order {
		for _, s := range specs {
			if s.Type() != "feature" {
				continue
			}
			if strings.Contains(strings.Join(reqPattern.FindAllString(s.Body, -1), " "), req) {
				covered++
				break
			}
		}
	}
	res.Requirements = jsonReqCoverage{Covered: covered, Total: len(order)}

	for _, s := range specs {
		res.Dependencies += len(s.Field("depends_on"))
	}
	if c := findCycle(specs); c != nil {
		res.Cycle = c
	}

	if ag, err := resolveAgent(cfg); err == nil && ag != nil {
		res.Agent = ag.name
	}
	return res
}

// --- ps ---

type jsonPsSpec struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Status  string         `json:"status"`
	Title   string         `json:"title"`
	LastRun *jsonPsLastRun `json:"last_apply,omitempty"`
}

type jsonPsLastRun struct {
	ID          string `json:"id"`
	Agent       string `json:"agent"`
	Model       string `json:"model,omitempty"`
	FinishedAt  string `json:"finished_at"`
	OK          bool   `json:"ok"`
	Disposition string `json:"disposition"`
	Worktree    bool   `json:"worktree"`
}

type psJSON struct {
	Repository string       `json:"repository"`
	InFlight   []jsonPsSpec `json:"in_flight"`
}

func buildPsJSON(st Store, flight []Spec, lastRuns map[string]applyJournalEntry) psJSON {
	res := psJSON{Repository: st.Root, InFlight: []jsonPsSpec{}}
	for _, s := range flight {
		item := jsonPsSpec{ID: s.ID(), Type: s.Type(), Status: s.Status(), Title: s.Title()}
		if e, ok := lastRuns[s.ID()]; ok {
			item.LastRun = &jsonPsLastRun{
				ID: e.ID, Agent: e.Agent, Model: e.Model, FinishedAt: e.FinishedAt,
				OK: e.OK, Disposition: e.Disposition, Worktree: e.Worktree,
			}
		}
		res.InFlight = append(res.InFlight, item)
	}
	return res
}
