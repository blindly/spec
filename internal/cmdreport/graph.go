package cmdreport

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/blindly/spec/internal/cmdcheck"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

const (
	edgeDepends = "depends_on"
	edgeCovers  = "covers"
	edgeReq     = "requirement"
	edgeFact    = "fact"
)

type graphNode struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Type   string `json:"type,omitempty"`
	Status string `json:"status,omitempty"`
}

type graphEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
}

type graphData struct {
	Nodes []graphNode `json:"nodes"`
	Edges []graphEdge `json:"edges"`
}

// GraphOpts selects which renderer, edge kinds, and optional query to run.
type GraphOpts struct {
	Format string   // text | mermaid | dot | json
	Kinds  []string // deps | covers | reqs | facts | all
	Impact string   // file path or spec id
}

// MultiFlag collects a repeatable string flag (--edges deps --edges covers).
type MultiFlag []string

func (m *MultiFlag) String() string { return strings.Join(*m, ",") }

func (m *MultiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func graphKindSet(kinds []string) (map[string]bool, error) {
	if len(kinds) == 0 {
		return map[string]bool{edgeDepends: true}, nil
	}
	set := map[string]bool{}
	for _, k := range kinds {
		switch k {
		case "all":
			set[edgeDepends], set[edgeCovers], set[edgeReq], set[edgeFact] = true, true, true, true
		case "deps":
			set[edgeDepends] = true
		case "covers":
			set[edgeCovers] = true
		case "reqs":
			set[edgeReq] = true
		case "facts":
			set[edgeFact] = true
		default:
			return nil, fmt.Errorf("unknown edge kind %q (want deps, covers, reqs, facts, or all)", k)
		}
	}
	return set, nil
}

func factRefKeys(body string) []string {
	seen := map[string]bool{}
	var keys []string
	for _, m := range repo.FactRefPattern.FindAllStringSubmatch(body, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			keys = append(keys, m[1])
		}
	}
	sort.Strings(keys)
	return keys
}

// requirementOwners maps each REQ id defined in a project body to that spec.
func requirementOwners(specs []spec.Spec) map[string]string {
	owners := map[string]string{}
	for _, s := range specs {
		if s.Type() != "project" {
			continue
		}
		for _, req := range repo.ReqPattern.FindAllString(s.Body, -1) {
			if _, ok := owners[req]; !ok {
				owners[req] = s.ID()
			}
		}
	}
	return owners
}

// buildGraph derives nodes and the selected edges from the specs.
func buildGraph(specs []spec.Spec, kinds map[string]bool) graphData {
	nodes := map[string]graphNode{}
	addNode := func(n graphNode) {
		if _, ok := nodes[n.ID]; !ok {
			nodes[n.ID] = n
		}
	}
	var edges []graphEdge

	owners := requirementOwners(specs)
	reqLabels := map[[2]string]map[string]bool{}

	for _, s := range specs {
		addNode(graphNode{ID: s.ID(), Kind: "spec", Label: s.ID() + ": " + s.Title(), Type: s.Type(), Status: s.Status()})
		if kinds[edgeDepends] {
			for _, dep := range s.Field("depends_on") {
				if ref, ok := cmdcheck.ParseCrossRepoRef(dep); ok {
					id := ref.Key()
					addNode(graphNode{ID: id, Kind: "external", Label: id})
					edges = append(edges, graphEdge{From: s.ID(), To: id, Kind: edgeDepends, Label: "external"})
					continue
				}
				edges = append(edges, graphEdge{From: s.ID(), To: dep, Kind: edgeDepends})
			}
		}
		if kinds[edgeCovers] {
			for _, file := range s.Field("covers") {
				addNode(graphNode{ID: file, Kind: "file", Label: file})
				edges = append(edges, graphEdge{From: s.ID(), To: file, Kind: edgeCovers})
			}
		}
		if kinds[edgeFact] {
			for _, key := range factRefKeys(s.Body) {
				id := "fact:" + key
				addNode(graphNode{ID: id, Kind: "fact", Label: key})
				edges = append(edges, graphEdge{From: s.ID(), To: id, Kind: edgeFact, Label: key})
			}
		}
		if kinds[edgeReq] && s.Type() == "feature" {
			for _, req := range repo.ReqPattern.FindAllString(s.Body, -1) {
				owner, ok := owners[req]
				if !ok || owner == s.ID() {
					continue
				}
				key := [2]string{s.ID(), owner}
				if reqLabels[key] == nil {
					reqLabels[key] = map[string]bool{}
				}
				reqLabels[key][req] = true
			}
		}
	}
	for key, labels := range reqLabels {
		list := make([]string, 0, len(labels))
		for req := range labels {
			list = append(list, req)
		}
		sort.Strings(list)
		edges = append(edges, graphEdge{From: key[0], To: key[1], Kind: edgeReq, Label: strings.Join(list, ",")})
	}

	// Cost of covers edges into shared plumbing: every spec that declares
	// `covers: main.go` would draw the same file node. Keep them; the JSON
	// consumer can filter by kind.
	edges = dedupeEdges(edges)

	nodeList := make([]graphNode, 0, len(nodes))
	for _, n := range nodes {
		if n.Label == "" {
			if s := findSpec(specs, n.ID); s != nil {
				n.Label = s.ID() + ": " + s.Title()
			} else {
				n.Label = n.ID
			}
		}
		nodeList = append(nodeList, n)
	}
	sort.Slice(nodeList, func(i, j int) bool { return nodeList[i].ID < nodeList[j].ID })
	return graphData{Nodes: nodeList, Edges: edges}
}

func dedupeEdges(edges []graphEdge) []graphEdge {
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		if edges[i].Kind != edges[j].Kind {
			return edges[i].Kind < edges[j].Kind
		}
		return edges[i].Label < edges[j].Label
	})
	out := edges[:0]
	for i, e := range edges {
		if i > 0 && e == edges[i-1] {
			continue
		}
		out = append(out, e)
	}
	return out
}

func findSpec(specs []spec.Spec, id string) *spec.Spec {
	for i := range specs {
		if specs[i].ID() == id {
			return &specs[i]
		}
	}
	return nil
}

// CmdGraph keeps the historical signature used by tests and callers.
func CmdGraph(out, errOut io.Writer, mermaid bool) error {
	format := "text"
	if mermaid {
		format = "mermaid"
	}
	return CmdGraphOpts(out, errOut, GraphOpts{Format: format})
}

func CmdGraphOpts(out, errOut io.Writer, opts GraphOpts) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	specs := st.Specs()
	if c := repo.FindCycle(specs); c != nil {
		fmt.Fprintln(errOut, "warning: dependency cycle:", strings.Join(c, " -> "))
	}
	kinds, err := graphKindSet(opts.Kinds)
	if err != nil {
		return err
	}
	if opts.Impact != "" {
		return renderImpact(out, specs, opts)
	}
	data := buildGraph(specs, kinds)
	return renderGraph(out, data, opts.Format)
}

func renderGraph(out io.Writer, data graphData, format string) error {
	switch format {
	case "text":
		return renderText(out, data)
	case "mermaid":
		return renderMermaid(out, data)
	case "dot":
		return renderDot(out, data)
	case "json":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	default:
		return fmt.Errorf("unknown format %q (want text, mermaid, dot, or json)", format)
	}
}

func renderText(out io.Writer, data graphData) error {
	if len(data.Edges) == 0 {
		fmt.Fprintln(out, "No dependencies declared (use `depends_on` frontmatter).")
		return nil
	}
	for _, e := range data.Edges {
		if e.Label != "" {
			fmt.Fprintf(out, "%s --> %s [%s: %s]\n", e.From, e.To, e.Kind, e.Label)
			continue
		}
		fmt.Fprintf(out, "%s --> %s\n", e.From, e.To)
	}
	return nil
}

func mermaidID(id string) string {
	r := strings.NewReplacer("-", "_", ":", "_", "/", "_", ".", "_")
	return r.Replace(id)
}

func renderMermaid(out io.Writer, data graphData) error {
	fmt.Fprintln(out, "graph TD")
	for _, n := range data.Nodes {
		fmt.Fprintf(out, "  %s[\"%s\"]\n", mermaidID(n.ID), n.Label)
	}
	for _, e := range data.Edges {
		if e.Label != "" {
			fmt.Fprintf(out, "  %s -->|%s| %s\n", mermaidID(e.From), e.Label, mermaidID(e.To))
			continue
		}
		fmt.Fprintf(out, "  %s --> %s\n", mermaidID(e.From), mermaidID(e.To))
	}
	return nil
}

func renderDot(out io.Writer, data graphData) error {
	fmt.Fprintln(out, "digraph specs {")
	fmt.Fprintln(out, "  rankdir=LR;")
	for _, n := range data.Nodes {
		fmt.Fprintf(out, "  %q [label=%q];\n", n.ID, n.Label)
	}
	for _, e := range data.Edges {
		if e.Label != "" {
			fmt.Fprintf(out, "  %q -> %q [label=%q];\n", e.From, e.To, e.Label)
			continue
		}
		fmt.Fprintf(out, "  %q -> %q;\n", e.From, e.To)
	}
	fmt.Fprintln(out, "}")
	return nil
}

type impactResult struct {
	Target   string   `json:"target"`
	Kind     string   `json:"kind"`
	Impacted []string `json:"impacted"`
}

// impactSet returns the upstream impact of target: for a file, the specs that
// cover it; for a spec id, that spec itself. It then includes every spec that
// transitively depends_on an impacted spec, so dependents (things that build
// on the target) are reported, not dependencies.
func impactSet(specs []spec.Spec, target string) (impactResult, error) {
	byID := map[string]spec.Spec{}
	for _, s := range specs {
		byID[s.ID()] = s
	}

	impacted := map[string]bool{}
	res := impactResult{Target: target, Kind: "spec"}
	if s, ok := byID[target]; ok {
		_ = s
		impacted[target] = true
	} else {
		rel := filepath.ToSlash(filepath.Clean(target))
		res.Kind = "file"
		for _, s := range specs {
			if git.CoveredBy(s.Field("covers"), rel) {
				impacted[s.ID()] = true
			}
		}
		if len(impacted) == 0 {
			return res, fmt.Errorf("no spec covers %s and no spec has id %s", target, target)
		}
	}

	// Reverse edges: dep -> specs that depend on it. then BFS from impacted.
	dependents := map[string][]string{}
	for _, s := range specs {
		for _, dep := range s.Field("depends_on") {
			dependents[dep] = append(dependents[dep], s.ID())
		}
	}
	queue := make([]string, 0, len(impacted))
	for id := range impacted {
		queue = append(queue, id)
	}
	sort.Strings(queue)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, dep := range dependents[id] {
			if !impacted[dep] {
				impacted[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	res.Impacted = make([]string, 0, len(impacted))
	for id := range impacted {
		res.Impacted = append(res.Impacted, id)
	}
	sort.Strings(res.Impacted)
	return res, nil
}

func renderImpact(out io.Writer, specs []spec.Spec, opts GraphOpts) error {
	res, err := impactSet(specs, opts.Impact)
	if err != nil {
		return err
	}
	if opts.Format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	if len(res.Impacted) == 0 {
		fmt.Fprintf(out, "No specs impacted by %s.\n", res.Target)
		return nil
	}
	for _, id := range res.Impacted {
		if s := findSpec(specs, id); s != nil {
			fmt.Fprintf(out, "%-9s %s\n", id, s.Title())
			continue
		}
		fmt.Fprintln(out, id)
	}
	return nil
}
