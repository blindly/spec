package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Cross-repo spec references (FEAT-103). A depends_on entry of the form
// "alias:SPEC-ID" names work in another local spec-managed repo. Alias
// resolution is offline and deterministic: an explicit repo_aliases:
// alias=path wins; otherwise a bare alias is matched against registered
// repos by directory basename. Cross-repo edges are read-only and one-way
// — this repo never writes to the referenced repo. When an alias, path, or
// spec cannot be resolved, the reference is reported as "unresolved" and
// treated as a blocker rather than a hard failure, so a missing sibling
// checkout never breaks validation.

// crossRepoRef is one parsed "alias:SPEC-ID" depends_on entry.
type crossRepoRef struct {
	alias  string
	specID string
}

// parseCrossRepoRef splits "alias:SPEC-ID". Local spec ids never contain a
// colon, so an unqualified id is not a cross-repo reference. The alias and
// id must both be nonempty and the id must look like a spec id (PREFIX-NNN).
func parseCrossRepoRef(entry string) (crossRepoRef, bool) {
	alias, id, ok := strings.Cut(entry, ":")
	if !ok {
		return crossRepoRef{}, false
	}
	alias, id = strings.TrimSpace(alias), strings.TrimSpace(id)
	if alias == "" || id == "" || strings.ContainsAny(id, ":/ \t") {
		return crossRepoRef{}, false
	}
	if !specIDPattern.MatchString(id) {
		return crossRepoRef{}, false
	}
	return crossRepoRef{alias: alias, specID: id}, true
}

// resolveRepoAlias maps an alias to a local repo root. Explicit
// repo_aliases: entries win; an unqualified alias otherwise matches a
// registered repo whose directory basename equals the alias. Returns ""
// when nothing matches.
func resolveRepoAlias(cfg Config, alias string) string {
	for _, pair := range cfg.RepoAliases {
		name, path, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(name) != alias {
			continue
		}
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		return abs
	}
	for _, root := range registeredRepos() {
		if filepath.Base(root) == alias {
			return root
		}
	}
	return ""
}

// crossRepoStatus classifies one resolved cross-repo dependency. status is
// the upstream spec's own status when found, or a marker otherwise.
type crossRepoStatus struct {
	ref       crossRepoRef
	root      string // resolved repo root, or "" when the alias is unknown
	title     string
	typ       string
	status    string
	found     bool // spec exists in the upstream repo
	satisfied bool // upstream spec satisfies a local depends_on
	detail    string
}

// loadCrossRepoStatus reads the upstream repo's specs and resolves ref.
// Satisfaction mirrors the type-aware local rules: implemented
// project/feature, implemented task, accepted ADR, active imported doc,
// and never a done/idea object.
func loadCrossRepoStatus(cfg Config, ref crossRepoRef) crossRepoStatus {
	res := crossRepoStatus{ref: ref, status: "unresolved"}
	root := resolveRepoAlias(cfg, ref.alias)
	if root == "" {
		res.detail = fmt.Sprintf("alias %q not found (set repo_aliases: %s=/path, or register the repo)", ref.alias, ref.alias)
		return res
	}
	if !isDir(filepath.Join(root, configDir)) {
		res.detail = fmt.Sprintf("alias %q resolves to %s, which is not a spec-managed repo", ref.alias, root)
		return res
	}
	res.root = root
	upstream := Store{Root: root}
	s := upstream.Get(ref.specID)
	if s == nil {
		res.status = "missing"
		res.detail = fmt.Sprintf("%s not found in %s", ref.specID, filepath.Base(root))
		return res
	}
	res.found = true
	res.title = s.Title()
	res.typ = s.Type()
	res.status = s.Status()
	res.satisfied = crossRepoSatisfied(loadConfig(root), *s)
	return res
}

// crossRepoSatisfied applies the same satisfaction semantics the local
// roadmap and lint use, generalized to any upstream type.
func crossRepoSatisfied(cfg Config, s Spec) bool {
	if s.Archived || cfg.IsDone(s.Status()) || s.IsIdea() || s.IsDeferred() {
		return false
	}
	switch s.Type() {
	case "project", "feature", "task":
		return s.Status() == "implemented"
	case "adr":
		return s.Status() == "accepted"
	case "imported":
		return !cfg.IsDone(s.Status())
	}
	return false
}

// crossRepoDeps returns the parsed cross-repo references declared by s,
// in declaration order.
func crossRepoDeps(s Spec) []crossRepoRef {
	var out []crossRepoRef
	for _, dep := range s.Field("depends_on") {
		if ref, ok := parseCrossRepoRef(dep); ok {
			out = append(out, ref)
		}
	}
	return out
}

// crossRepoKey is the canonical display id for an edge/JSON label.
func (r crossRepoRef) key() string { return r.alias + ":" + r.specID }

// resolveCrossRepoAll resolves every distinct cross-repo ref across specs
// once, so roadmap/graph/check share one filesystem pass. Keys are the
// canonical "alias:SPEC-ID" strings.
func resolveCrossRepoAll(cfg Config, specs []Spec) map[string]crossRepoStatus {
	seen := map[string]bool{}
	out := map[string]crossRepoStatus{}
	for _, s := range specs {
		for _, ref := range crossRepoDeps(s) {
			key := ref.key()
			if seen[key] {
				continue
			}
			seen[key] = true
			out[key] = loadCrossRepoStatus(cfg, ref)
		}
	}
	return out
}

// sortedCrossRepoKeys returns the map keys in sorted order for stable output.
func sortedCrossRepoKeys(m map[string]crossRepoStatus) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// specIDPattern matches a typed spec id like FEAT-020 or PROJ-001.
var specIDPattern = regexp.MustCompile(`^(?:PROJ|FEAT|TASK|ADR|DOC|IDEA)-\d+$`)

// crossRepoUnresolvedSummary formats unresolved refs for validation.
func crossRepoUnresolvedSummary(states map[string]crossRepoStatus) []string {
	var out []string
	for _, key := range sortedCrossRepoKeys(states) {
		if s := states[key]; !s.found {
			msg := key
			if s.detail != "" {
				msg += " — " + s.detail
			}
			out = append(out, msg)
		}
	}
	return out
}
