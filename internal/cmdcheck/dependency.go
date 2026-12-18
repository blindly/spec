package cmdcheck

import (
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/spec"
)

type RoadmapDependency struct {
	Id        string
	Title     string
	Typ       string
	Status    string
	Path      string
	Missing   bool
	Satisfied bool
	External  bool   // cross-repo reference
	repo      string // resolved upstream repo root (external only)
	RepoName  string // display name (alias or basename)
	Detail    string // human explanation when unresolved
}

// RoadmapDependencyState resolves one dependency using the type-aware
// satisfaction rules in FEAT-063.
func RoadmapDependencyState(cfg config.Config, byID map[string]spec.Spec, id string) RoadmapDependency {
	if ref, ok := ParseCrossRepoRef(id); ok {
		return crossRepoRoadmapDependency(cfg, ref)
	}
	d := RoadmapDependency{Id: id, Status: "missing", Missing: true}
	s, ok := byID[id]
	if !ok {
		return d
	}
	d = RoadmapDependency{
		Id:     id,
		Title:  s.Title(),
		Typ:    s.Type(),
		Status: s.Status(),
		Path:   s.Path,
	}
	switch s.Type() {
	case "project", "feature":
		d.Satisfied = s.Status() == "implemented" && !s.Archived
	case "task":
		// Completed tasks are execution history, so later archiving does not
		// undo the fact that the prerequisite work was completed.
		d.Satisfied = s.Status() == "implemented"
	case "adr":
		d.Satisfied = s.Status() == "accepted" && !s.Archived
	case "imported":
		d.Satisfied = !s.Archived && !cfg.IsDone(s.Status())
	}
	if cfg.IsDone(s.Status()) || s.IsIdea() || s.IsDeferred() {
		d.Satisfied = false
	}
	return d
}

// crossRepoRoadmapDependency adapts a resolved cross-repo reference into
// the roadmap's dependency shape. Unresolved refs report missing=true and
// a human detail so the blocked section can explain them.
func crossRepoRoadmapDependency(cfg config.Config, ref crossRepoRef) RoadmapDependency {
	st := loadCrossRepoStatus(cfg, ref)
	d := RoadmapDependency{
		Id:       ref.Key(),
		Title:    st.title,
		Typ:      st.typ,
		Status:   st.status,
		External: true,
		repo:     st.root,
		RepoName: ref.alias,
		Detail:   st.detail,
	}
	if !st.found {
		d.Missing = true
		d.Satisfied = false
		return d
	}
	d.Satisfied = st.satisfied
	return d
}
