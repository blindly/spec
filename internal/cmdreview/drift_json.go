package cmdreview

import (
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
)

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

func buildDriftJSON(g *git.Repo, stale, gaps []*git.Info, uncovered []string) driftJSON {
	res := driftJSON{Git: g != nil, Specs: []jsonDriftSpec{}, CoverageGaps: []jsonDriftSpec{}, Uncovered: repo.NonNilStrings(uncovered)}
	toJSON := func(d *git.Info) jsonDriftSpec {
		commits := []jsonDriftCommit{}
		for _, c := range d.Commits {
			commits = append(commits, jsonDriftCommit{SHA: c.SHA, Date: c.Date, Subject: c.Subject})
		}
		return jsonDriftSpec{
			ID:            d.Spec.ID(),
			Title:         d.Spec.Title(),
			Status:        d.Spec.Status(),
			Files:         repo.NonNilStrings(d.Files),
			ExplicitFiles: repo.NonNilStrings(d.Files),
			InferredFiles: repo.NonNilStrings(d.InferredFiles),
			Commits:       commits,
			Uncommitted:   repo.NonNilStrings(d.Uncommitted),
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
