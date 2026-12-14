// Package skills holds skill library, installation, and diff plumbing that
// does not depend on the spec store.
package skills

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// DiffFileSets prints file-level adds/removes and a unified diff per file
// present on both sides but differing.
func DiffFileSets(out io.Writer, aLabel string, a map[string][]byte, bLabel string, b map[string][]byte) {
	var names []string
	seen := map[string]bool{}
	for n := range a {
		names = append(names, n)
		seen[n] = true
	}
	for n := range b {
		if !seen[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, rel := range names {
		av, inA := a[rel]
		bv, inB := b[rel]
		switch {
		case !inA:
			fmt.Fprintf(out, "only in %s: %s\n", bLabel, rel)
		case !inB:
			fmt.Fprintf(out, "only in %s: %s\n", aLabel, rel)
		case bytes.Equal(av, bv):
		case IsBinary(av) || IsBinary(bv):
			fmt.Fprintf(out, "binary files differ: %s\n", rel)
		default:
			fmt.Fprint(out, UnifiedDiff(
				filepath.ToSlash(filepath.Join(aLabel, rel)),
				filepath.ToSlash(filepath.Join(bLabel, rel)), av, bv))
		}
	}
}

// IsBinary reports whether data contains a NUL byte.
func IsBinary(data []byte) bool {
	return bytes.IndexByte(data, 0) >= 0
}

// DiffOp is one line of a unified diff edit script.
type DiffOp struct {
	Kind byte // ' ' context, '-' removed, '+' added
	Text string
}

// UnifiedDiff renders a as removed ("-") and b as added ("+") with three
// lines of context, in the usual unified shape.
func UnifiedDiff(aLabel, bLabel string, a, b []byte) string {
	al := strings.Split(strings.TrimSuffix(string(a), "\n"), "\n")
	bl := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	ops := DiffOps(al, bl)
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", aLabel, bLabel)
	const ctx = 3
	for i := 0; i < len(ops); {
		for i < len(ops) && ops[i].Kind == ' ' {
			i++
		}
		if i == len(ops) {
			break
		}
		h0 := i - ctx
		if h0 < 0 {
			h0 = 0
		}
		last := i
		for j := i; j < len(ops); {
			if ops[j].Kind != ' ' {
				last = j
				j++
				continue
			}
			k := j
			for k < len(ops) && ops[k].Kind == ' ' {
				k++
			}
			if k == len(ops) || k-j > 2*ctx {
				break
			}
			j = k
		}
		h1 := last + ctx + 1
		if h1 > len(ops) {
			h1 = len(ops)
		}
		var aStart, bStart, aLen, bLen int
		for _, o := range ops[:h0] {
			if o.Kind != '+' {
				aStart++
			}
			if o.Kind != '-' {
				bStart++
			}
		}
		for _, o := range ops[h0:h1] {
			if o.Kind != '+' {
				aLen++
			}
			if o.Kind != '-' {
				bLen++
			}
		}
		fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", aStart+1, aLen, bStart+1, bLen)
		for _, o := range ops[h0:h1] {
			fmt.Fprintf(&sb, "%c%s\n", o.Kind, o.Text)
		}
		i = h1
	}
	return sb.String()
}

// DiffOps computes the line edit script from a to b: common prefix and suffix
// become context for free, the middle is solved with a small LCS (capped —
// pathological inputs degrade to a wholesale rewrite).
func DiffOps(a, b []string) []DiffOp {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var ops []DiffOp
	for _, l := range a[:pre] {
		ops = append(ops, DiffOp{' ', l})
	}
	ops = append(ops, MidOps(a[pre:len(a)-suf], b[pre:len(b)-suf])...)
	for _, l := range a[len(a)-suf:] {
		ops = append(ops, DiffOp{' ', l})
	}
	return ops
}

const maxLCSCells = 4 << 20

// MidOps computes the edit script for the changed middle after removing a
// common prefix and suffix.
func MidOps(a, b []string) []DiffOp {
	var ops []DiffOp
	n, m := len(a), len(b)
	if n*m > maxLCSCells {
		for _, l := range a {
			ops = append(ops, DiffOp{'-', l})
		}
		for _, l := range b {
			ops = append(ops, DiffOp{'+', l})
		}
		return ops
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case a[i] == b[j]:
				dp[i][j] = dp[i+1][j+1] + 1
			case dp[i+1][j] >= dp[i][j+1]:
				dp[i][j] = dp[i+1][j]
			default:
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, DiffOp{' ', a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, DiffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, DiffOp{'+', b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, DiffOp{'-', a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, DiffOp{'+', b[j]})
	}
	return ops
}
