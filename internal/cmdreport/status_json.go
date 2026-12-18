package cmdreport

import (
	"strings"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/cmdskill"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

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

type JsonStatus struct {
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

func buildStatusJSON(st spec.Store, cfg config.Config) JsonStatus {
	specs := st.Specs()
	res := JsonStatus{
		Repository: st.Root,
		Git:        repo.NonNilStrings(gitStatusLines(st.Root)),
		Inbox:      map[string]int{},
		ByType:     map[string]int{},
		ByStatus:   map[string]int{},
		Cycle:      []string{},
		Reminders:  jsonReminders{Due: []string{}},
	}
	if _, source := repo.RoleFor(st, cfg); source != "" {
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
	targets := cmdskill.SkillTargets(cfg)
	repoSet := cmdskill.StringSet(config.ConfigFileSkills(config.RepoConfigPath(st.Root)))
	globalSet := cmdskill.StringSet(config.ConfigFileSkills(config.GlobalConfigPath()))
	var globalTargets []string
	for _, name := range cmdskill.SkillNames(st, cfg) {
		src := cmdskill.ResolveSkill(st, cfg, name)
		switch src.Kind {
		case "repo":
			local++
		case "library", "built-in":
			managed++
		}
		if cmdskill.IsDir(cmdskill.RepoSkillDir(st.Root, name)) || repoSet[name] {
			stale += statusSkillTargetProblems(st.Root, targets, name, src)
		}
		if cmdskill.SkillUsesGlobalTargets(st, repoSet, globalSet, name) {
			if globalTargets == nil {
				globalTargets = cmdskill.SkillGlobalTargets()
			}
			stale += statusSkillTargetProblems(st.Root, globalTargets, name, cmdskill.ResolveGlobalSkill(name))
		}
	}
	res.Skills = jsonCounts{Managed: managed, Local: local, Available: len(cmdskill.AvailableSkills(st, cfg)), Stale: stale}
	res.SpecHooks = cmdskill.SpecHooksSummary(st.Root)

	if rs := repo.LoadReminders(st.Root); len(rs) > 0 {
		res.Reminders.Total = len(rs)
		for _, r := range repo.DueReminders(st.Root) {
			res.Reminders.Due = append(res.Reminders.Due, r.ID)
		}
	}

	defined := map[string]bool{}
	var order []string
	for _, s := range specs {
		if s.Type() != "project" {
			continue
		}
		for _, m := range repo.ReqPattern.FindAllString(s.Body, -1) {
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
			if strings.Contains(strings.Join(repo.ReqPattern.FindAllString(s.Body, -1), " "), req) {
				covered++
				break
			}
		}
	}
	res.Requirements = jsonReqCoverage{Covered: covered, Total: len(order)}

	for _, s := range specs {
		res.Dependencies += len(s.Field("depends_on"))
	}
	if c := repo.FindCycle(specs); c != nil {
		res.Cycle = c
	}

	if ag, err := agent.Resolve(cfg); err == nil && ag != nil {
		res.Agent = ag.Name
	}
	return res
}
