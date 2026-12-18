package repo

import (
	"github.com/blindly/spec/internal/spec"
)

// FindCycle returns one dependency cycle (as an id path) or nil if the
// depends_on graph is acyclic.
func FindCycle(specs []spec.Spec) []string {
	deps := map[string][]string{}
	for _, s := range specs {
		deps[s.ID()] = s.Field("depends_on")
	}
	const (
		white, gray, black = 0, 1, 2
	)
	color := map[string]int{}
	var stack []string
	var cycle []string
	var visit func(id string) bool
	visit = func(id string) bool {
		color[id] = gray
		stack = append(stack, id)
		for _, dep := range deps[id] {
			if _, known := deps[dep]; !known {
				continue
			}
			switch color[dep] {
			case gray: // back edge — found a cycle
				for i, v := range stack {
					if v == dep {
						cycle = append([]string{}, stack[i:]...)
						cycle = append(cycle, dep)
						return true
					}
				}
			case white:
				if visit(dep) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
		return false
	}
	for _, s := range specs {
		if color[s.ID()] == white && visit(s.ID()) {
			return cycle
		}
	}
	return nil
}
