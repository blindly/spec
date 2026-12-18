package cmdspec

import (
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

type jsonIdea struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	Title         string `json:"title"`
	Path          string `json:"path"`
	Archived      bool   `json:"archived"`
	Deferred      bool   `json:"deferred"`
	SuggestedType string `json:"suggested_type,omitempty"`
	Debris        bool   `json:"debris"`
}

type InboxJSON struct {
	All         bool       `json:"all"`
	Ideas       []jsonIdea `json:"ideas"`
	DebrisCount int        `json:"debris_count"`
}

func buildInboxJSON(st spec.Store, cfg config.Config, all bool) InboxJSON {
	res := InboxJSON{All: all, Ideas: []jsonIdea{}}
	valid := cmdskill.StringSet(cfg.IdeaStatuses)
	for _, s := range st.Specs() {
		if !s.IsIdea() || (!all && (s.Archived || s.Status() == repo.IdeaDiscarded)) {
			continue
		}
		debris := spec.MetaGet(s.Meta, "promoted_to", "") != "" || !valid[s.Status()]
		if debris {
			res.DebrisCount++
		}
		res.Ideas = append(res.Ideas, jsonIdea{
			ID:            s.ID(),
			Status:        s.Status(),
			Title:         s.Title(),
			Path:          repo.RelSlash(st.Root, s.Path),
			Archived:      s.Archived,
			Deferred:      s.IsDeferred(),
			SuggestedType: spec.MetaGet(s.Meta, "suggested_type", ""),
			Debris:        debris,
		})
	}
	return res
}
