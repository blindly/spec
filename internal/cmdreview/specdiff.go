package cmdreview

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

const (
	diffBehavior   = "behavior"
	diffSpecUpdate = "spec_update"
	diffWorkflow   = "spec_workflow"
)

type diffReport struct {
	Source            string               `json:"source"`
	Base              string               `json:"base"`
	Staged            bool                 `json:"staged"`
	Files             []diffReportFile     `json:"files"`
	SpecUpdates       []diffSpecUpdateInfo `json:"spec_updates"`
	UncoveredBehavior []string             `json:"uncovered_behavior"`
	Summary           diffSummaryCounts    `json:"summary"`
	Readiness         diffReadiness        `json:"readiness"`
	Patch             *string              `json:"patch,omitempty"`
}

type diffReportFile struct {
	Path string `json:"path"`
	diffChange
	Classification       string   `json:"classification"`
	CoveringSpecs        []string `json:"covering_specs"`
	ExecutionSpecs       []string `json:"execution_specs"`
	UpdatedCoveringSpecs []string `json:"updated_covering_specs"`
	GoverningSpecUpdated bool     `json:"governing_spec_updated"`
}

type diffSpecUpdateInfo struct {
	Path   string `json:"path"`
	ID     string `json:"id,omitempty"`
	Type   string `json:"type,omitempty"`
	Status string `json:"status,omitempty"`
	old    bool
}

type diffSummaryCounts struct {
	Total        int `json:"total"`
	Behavior     int `json:"behavior"`
	Covered      int `json:"covered"`
	Uncovered    int `json:"uncovered"`
	SpecUpdate   int `json:"spec_update"`
	SpecWorkflow int `json:"spec_workflow"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
	Binary       int `json:"binary"` // number of binary diff entries (a rename is one entry)
}

type diffReadiness struct {
	BehaviorChanged                             bool   `json:"behavior_changed"`
	ProjectOrFeatureSpecUpdated                 bool   `json:"project_or_feature_spec_updated"`
	CoveredBehaviorFiles                        int    `json:"covered_behavior_files"`
	CoveredBehaviorFilesWithUpdatedCoveringSpec int    `json:"covered_behavior_files_with_updated_covering_spec"`
	Reason                                      string `json:"reason"`
}

func CmdDiff(out io.Writer, args []string) error {
	var sel diffSelection
	var patch, jsonMode, short bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--staged":
			sel.staged = true
		case arg == "--patch":
			patch = true
		case arg == "--json":
			jsonMode = true
		case arg == "--short":
			short = true
		case arg == "--base" || strings.HasPrefix(arg, "--base="):
			if sel.base != "" {
				return fmt.Errorf("--base may only be specified once")
			}
			if arg == "--base" {
				i++
				if i == len(args) || strings.HasPrefix(args[i], "-") {
					return fmt.Errorf("--base requires a ref")
				}
				sel.base = args[i]
			} else {
				sel.base = strings.TrimPrefix(arg, "--base=")
			}
			if sel.base == "" {
				return fmt.Errorf("--base requires a ref")
			}
		default:
			return fmt.Errorf("unexpected argument %q (see spec help diff)", arg)
		}
	}
	if sel.staged && sel.base != "" {
		return fmt.Errorf("--staged and --base are mutually exclusive")
	}
	if short && jsonMode {
		return fmt.Errorf("--short cannot be combined with --json; omit --short for machine-readable output")
	}
	if short && patch {
		return fmt.Errorf("--short cannot be combined with --patch; omit --short to include the patch")
	}
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	changes, err := collectGitDiff(st.Root, sel, patch)
	if err != nil {
		return fmt.Errorf("could not collect the diff: %w", err)
	}
	report, err := buildDiffReport(st, sel, changes)
	if err != nil {
		return err
	}
	if patch {
		report.Patch = &changes.patch
	}
	if jsonMode {
		return json.NewEncoder(out).Encode(report)
	}
	if short {
		return report.writeShort(out)
	}
	return report.writeHuman(out, sel, changes.hasHead)
}

func buildDiffReport(st spec.Store, sel diffSelection, changes selectedGitDiff) (diffReport, error) {
	r := diffReport{
		Source: sel.source(), Base: sel.base, Staged: sel.staged,
		Files:       make([]diffReportFile, 0, len(changes.paths)),
		SpecUpdates: []diffSpecUpdateInfo{}, UncoveredBehavior: []string{},
		Summary: diffSummaryCounts{Total: len(changes.paths), Additions: changes.added, Deletions: changes.deleted, Binary: changes.binary},
	}
	g := DiffGit{Root: st.Root}
	var specs []spec.Spec
	loaded := false
	for _, p := range changes.paths {
		f := diffReportFile{Path: p.path, diffChange: p.diffChange, CoveringSpecs: []string{}, ExecutionSpecs: []string{}, UpdatedCoveringSpecs: []string{}}
		switch {
		case strings.HasPrefix(p.path, repo.SpecDir+"/"):
			f.Classification = diffSpecUpdate
			update, err := resolveDiffSpec(g, sel, p)
			if err != nil {
				return r, fmt.Errorf("read changed spec %q: %w", p.path, err)
			}
			r.SpecUpdates = append(r.SpecUpdates, update)
			if governingSpecType(update.Type) {
				r.Readiness.ProjectOrFeatureSpecUpdated = true
			}
			r.Summary.SpecUpdate++
		case strings.HasPrefix(p.path, repo.ConfigDir+"/"):
			f.Classification = diffWorkflow
			r.Summary.SpecWorkflow++
		default:
			f.Classification = diffBehavior
			if !loaded {
				// Coverage uses current repository metadata, even for index/range diffs.
				var err error
				specs, err = st.ReadSpecs(true)
				if err != nil {
					return r, fmt.Errorf("read spec coverage: %w", err)
				}
				loaded = true
			}
			for _, s := range specs { // store metadata is sorted by ID
				if s.Archived || s.Status() == "deprecated" || s.Status() == "rejected" || !git.CoveredBy(s.Field("covers"), p.path) {
					continue
				}
				if governingSpecType(s.Type()) {
					f.CoveringSpecs = appendID(f.CoveringSpecs, s.ID())
				} else if s.Type() == "task" {
					f.ExecutionSpecs = appendID(f.ExecutionSpecs, s.ID())
				}
			}
			r.Summary.Behavior++
			if len(f.CoveringSpecs) > 0 {
				r.Summary.Covered++
			} else {
				r.Summary.Uncovered++
				r.UncoveredBehavior = append(r.UncoveredBehavior, p.path)
			}
		}
		r.Files = append(r.Files, f)
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return diffReport{}, err
	}
	updatedGoverning := map[string]bool{}
	for _, u := range r.SpecUpdates {
		if !u.old && validGoverningDiffSpecUpdate(u, cfg) {
			updatedGoverning[u.ID] = true
		}
	}
	for i := range r.Files {
		f := &r.Files[i]
		if f.Classification != diffBehavior {
			continue
		}
		if len(f.CoveringSpecs) == 0 {
			continue
		}
		r.Readiness.CoveredBehaviorFiles++
		for _, id := range f.CoveringSpecs {
			if updatedGoverning[id] {
				f.UpdatedCoveringSpecs = append(f.UpdatedCoveringSpecs, id)
			}
		}
		f.GoverningSpecUpdated = len(f.UpdatedCoveringSpecs) > 0
		if f.GoverningSpecUpdated {
			r.Readiness.CoveredBehaviorFilesWithUpdatedCoveringSpec++
		}
	}

	r.Readiness.BehaviorChanged = r.Summary.Behavior > 0
	correlation := fmt.Sprintf("governing-spec correlation: %d/%d covered behavior files", r.Readiness.CoveredBehaviorFilesWithUpdatedCoveringSpec, r.Readiness.CoveredBehaviorFiles)
	switch {
	case r.Summary.Total == 0:
		r.Readiness.Reason = "no changes; " + correlation + " (advisory; spec commit enforces the workflow)"
	case !r.Readiness.BehaviorChanged:
		r.Readiness.Reason = "spec/process-only diff; " + correlation + " (advisory; spec commit enforces the workflow)"
	case r.Readiness.ProjectOrFeatureSpecUpdated:
		r.Readiness.Reason = "behavior files changed; project/feature spec update present; " + correlation + " (advisory only; spec commit enforces the workflow)"
	default:
		r.Readiness.Reason = "behavior files changed; no project/feature spec update; " + correlation + " (advisory; spec commit needs the governing spec update or an appropriate spec-neutral attestation or exemption)"
	}
	return r, nil
}

func governingSpecType(t string) bool { return t == "project" || t == "feature" }

// appendID deduplicates IDs as we visit specs in sorted order.
func appendID(ids []string, id string) []string {
	if n := len(ids); n == 0 || ids[n-1] != id {
		return append(ids, id)
	}
	return ids
}

// validGoverningDiffSpecUpdate is stricter than resolveDiffSpec: display may
// use partial metadata, but correlation needs a structurally valid current
// side. A missing/invalid status or a type/directory mismatch is malformed
// metadata and cannot satisfy governing correlation.
func validGoverningDiffSpecUpdate(u diffSpecUpdateInfo, cfg config.Config) bool {
	if u.ID == "" || !governingSpecType(u.Type) || u.Status == "" || !cfg.ValidStatusFor(u.Type, u.Status) {
		return false
	}
	parts := strings.Split(filepath.ToSlash(u.Path), "/")
	if len(parts) < 3 || parts[0] != repo.SpecDir {
		return false
	}
	parts = parts[1:]
	if parts[0] == repo.ArchiveDirName {
		if len(parts) < 3 {
			return false
		}
		parts = parts[1:]
	}
	return parts[0] == spec.TypeDir(u.Type)
}

func resolveDiffSpec(g DiffGit, sel diffSelection, p diffPath) (diffSpecUpdateInfo, error) {
	u := diffSpecUpdateInfo{Path: p.path, old: p.old}
	if !strings.HasSuffix(p.path, ".md") {
		return u, nil
	}
	data, err := g.specData(p, sel)
	if err != nil {
		return u, err
	}
	meta, _ := spec.ParseFrontmatter(spec.ToUTF8(data))
	// Only explicit metadata identifies an update: the store's filename and
	// directory fallback would mistake arbitrary Markdown for a living spec.
	id, typ, status := meta["id"], meta["type"], meta["status"]
	if len(id) != 1 || len(typ) != 1 || len(status) > 1 {
		return u, nil
	}
	prefix := repo.Prefixes[typ[0]] + "-"
	if prefix == "-" || !strings.HasPrefix(id[0], prefix) || len(id[0]) == len(prefix) {
		return u, nil
	}
	u.ID, u.Type = id[0], typ[0]
	if len(status) == 1 {
		u.Status = status[0]
	}
	return u, nil
}

// compactDiffSpecIDs keeps human output bounded for shared plumbing while
// JSON retains the complete deterministic ID arrays. The threshold deliberately
// matches drift's shared-file cutoff.
func compactDiffSpecIDs(ids []string, label string) string {
	if len(ids) >= git.SharedFileCoverers {
		return fmt.Sprintf("%d %s (shared coverage)", len(ids), label)
	}
	return strings.Join(ids, ", ")
}

// compactDiffUpdatedSpecIDs bounds correlation annotations without hiding
// whether a covering spec changed. Updated IDs are high-signal, so small
// lists remain explicit.
func compactDiffUpdatedSpecIDs(ids []string) string {
	if len(ids) >= git.SharedFileCoverers {
		return fmt.Sprintf("%d covering specs", len(ids))
	}
	return strings.Join(ids, ", ")
}

// Keep even IDs from malformed metadata on the same output line.
func shortDiffSpecIDs(ids []string) string {
	quoted := strconv.QuoteToASCII(strings.Join(ids, ", "))
	return quoted[1 : len(quoted)-1]
}

func (r diffReport) writeShort(out io.Writer) error {
	var b strings.Builder
	for _, f := range r.Files {
		fmt.Fprintf(&b, "%s %s  ", f.ChangeStatus, strconv.QuoteToASCII(f.Path))
		if f.ChangeRole != "" {
			fmt.Fprintf(&b, "%s %s; ", f.ChangeRole, strconv.QuoteToASCII(f.RelatedPath))
		}
		switch f.Classification {
		case diffSpecUpdate:
			b.WriteString("spec\n")
		case diffWorkflow:
			b.WriteString("workflow\n")
		default:
			if len(f.CoveringSpecs) == 0 {
				b.WriteString("uncovered\n")
				continue
			}
			updated := "none"
			if len(f.UpdatedCoveringSpecs) > 0 {
				updated = shortDiffSpecIDs(f.UpdatedCoveringSpecs)
			}
			fmt.Fprintf(&b, "covering: %s; updated: %s\n", shortDiffSpecIDs(f.CoveringSpecs), updated)
		}
	}
	if !r.Readiness.BehaviorChanged || r.Readiness.ProjectOrFeatureSpecUpdated {
		b.WriteString("ready\n")
	} else {
		fmt.Fprintf(&b, "blocked: %s\n", r.Readiness.Reason)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func (r diffReport) writeHuman(out io.Writer, sel diffSelection, hasHead bool) error {
	var b strings.Builder
	against := "HEAD"
	if !hasHead {
		against = "empty tree"
	}
	source := "working tree vs " + against
	if sel.staged {
		source = "staged changes vs " + against
	} else if sel.base != "" {
		source = displayDiffPath(sel.base) + "...HEAD"
	}
	s := r.Summary
	fmt.Fprintf(&b, "Diff: %s — %d file(s) (+%d -%d", source, s.Total, s.Additions, s.Deletions)
	if s.Binary > 0 {
		fmt.Fprintf(&b, ", %d binary", s.Binary)
	}
	b.WriteString(")\n")
	if s.Total == 0 {
		b.WriteString("No changes.\n")
	}
	var covered, taskOnly, uncovered, updates, workflow []string
	for _, f := range r.Files {
		name := displayDiffPath(f.Path)
		switch f.Classification {
		case diffBehavior:
			if len(f.CoveringSpecs) > 0 {
				line := name + " — " + compactDiffSpecIDs(f.CoveringSpecs, "governing specs")
				if len(f.ExecutionSpecs) > 0 {
					line += " (execution: " + compactDiffSpecIDs(f.ExecutionSpecs, "execution specs") + ")"
				}
				if len(f.UpdatedCoveringSpecs) > 0 {
					line += " (updated: " + compactDiffUpdatedSpecIDs(f.UpdatedCoveringSpecs) + ")"
				} else {
					line += " (no covering spec update)"
				}
				covered = append(covered, line)
			} else if len(f.ExecutionSpecs) > 0 {
				taskOnly = append(taskOnly, name+" — "+compactDiffSpecIDs(f.ExecutionSpecs, "execution specs"))
			}
		case diffWorkflow:
			workflow = append(workflow, name)
		}
	}
	for _, p := range r.UncoveredBehavior {
		uncovered = append(uncovered, displayDiffPath(p))
	}
	for _, u := range r.SpecUpdates {
		line := displayDiffPath(u.Path)
		if u.ID != "" {
			line += " — " + u.ID + " (" + u.Type
			if u.Status != "" {
				line += ", " + u.Status
			}
			line += ")"
		}
		updates = append(updates, line)
	}
	section := func(title string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n%s:\n  %s\n", title, strings.Join(lines, "\n  "))
		}
	}
	section("Covered behavior", covered)
	section("Execution coverage only", taskOnly)
	section("Uncovered behavior", uncovered)
	section("Spec updates", updates)
	section("Spec workflow", workflow)
	fmt.Fprintf(&b, "\nReadiness: %s\n", r.Readiness.Reason)
	if _, err := io.WriteString(out, b.String()); err != nil {
		return err
	}
	if r.Patch != nil && *r.Patch != "" {
		if _, err := io.WriteString(out, "\n"); err != nil {
			return err
		}
		_, err := io.WriteString(out, *r.Patch)
		return err
	}
	return nil
}
