package cmdreport

import (
	"sort"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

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

type RoadmapJSON struct {
	Mode     string             `json:"mode"`
	Ready    []jsonRoadmapSpec  `json:"ready"`
	Blocked  []jsonBlocked      `json:"blocked"`
	Ideas    []jsonRoadmapSpec  `json:"ideas"`
	Deferred []jsonRoadmapSpec  `json:"deferred"`
	Groups   []jsonRoadmapGroup `json:"groups,omitempty"`
}

type jsonRoadmapGroup struct {
	Status string            `json:"status"`
	Specs  []jsonRoadmapSpec `json:"specs"`
}

func roadmapSpecJSON(st spec.Store, s spec.Spec) jsonRoadmapSpec {
	return jsonRoadmapSpec{ID: s.ID(), Title: s.Title(), Type: s.Type(), Status: s.Status(), Path: repo.RelSlash(st.Root, s.Path)}
}

func buildOperationalRoadmapJSON(st spec.Store, cfg config.Config) RoadmapJSON {
	rm := CollectOperationalRoadmap(st, cfg)
	res := RoadmapJSON{Mode: "operational", Ready: []jsonRoadmapSpec{}, Blocked: []jsonBlocked{}, Ideas: []jsonRoadmapSpec{}, Deferred: []jsonRoadmapSpec{}}
	for _, e := range rm.Ready {
		res.Ready = append(res.Ready, roadmapSpecJSON(st, e.spec))
	}
	for _, e := range rm.Blocked {
		b := jsonBlocked{Spec: roadmapSpecJSON(st, e.spec), Blockers: []jsonRoadmapDep{}}
		for _, d := range e.Blockers {
			b.Blockers = append(b.Blockers, jsonRoadmapDep{
				ID: d.Id, Title: d.Title, Type: d.Typ, Status: d.Status, Missing: d.Missing, Satisfied: d.Satisfied,
				External: d.External, Repo: d.RepoName, Detail: d.Detail,
			})
		}
		res.Blocked = append(res.Blocked, b)
	}
	for _, s := range rm.ideas {
		res.Ideas = append(res.Ideas, roadmapSpecJSON(st, s))
	}
	for _, s := range rm.deferred {
		res.Deferred = append(res.Deferred, roadmapSpecJSON(st, s))
	}
	return res
}

func buildInventoryRoadmapJSON(st spec.Store, cfg config.Config) RoadmapJSON {
	groups := map[string][]spec.Spec{}
	for _, s := range st.Specs() {
		if s.IsIdea() || s.Archived || s.IsCompletedTask() {
			continue
		}
		groups[s.Status()] = append(groups[s.Status()], s)
	}
	var order []string
	order = append(order, cfg.Statuses...)
	var extra []string
	for s := range groups {
		if !cfg.ValidStatus(s) {
			extra = append(extra, s)
		}
	}
	sort.Strings(extra)
	order = append(order, extra...)
	res := RoadmapJSON{Mode: "inventory", Ready: []jsonRoadmapSpec{}, Blocked: []jsonBlocked{}, Ideas: []jsonRoadmapSpec{}, Deferred: []jsonRoadmapSpec{}, Groups: []jsonRoadmapGroup{}}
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
