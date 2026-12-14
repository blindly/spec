package git

import (
	"fmt"
	"io"
	"strings"
)

// SpecCoverageGate refuses a push range that changes files outside specs/
// and .spec/ without a spec change, unless every new commit attests
// spec-neutrality (Spec-Exempt trailer or non-feat: prefix).
// Callers bypass it for SPEC_SKIP=1 — same contract as the pre-push
// hook — or for spec push's explicit --force one-shot escape.
func SpecCoverageGate(root, rangeSpec, command, bypass string, errOut io.Writer) error {
	changed := OutputLines(Must(root, append([]string{"log", "--format=", "--name-only"}, strings.Fields(rangeSpec)...)...))
	outside, covered := CoveragePathFlags(changed)
	if !outside || covered {
		return nil
	}
	shas := strings.Fields(Must(root, append([]string{"rev-list", "--no-merges"}, strings.Fields(rangeSpec)...)...))
	unmarked := UnattestedCommits(root, shas)
	if len(unmarked) == 0 {
		return nil
	}
	fmt.Fprintf(errOut, "%s: code changed without a spec update, and these commits\n", command)
	fmt.Fprintln(errOut, "           lack a 'Spec-Exempt: <reason>' trailer or non-feat: prefix:")
	for _, c := range unmarked {
		fmt.Fprintln(errOut, "            "+c)
	}
	fmt.Fprintln(errOut, "           add or amend a spec under specs/ (see: spec new feature),")
	fmt.Fprintln(errOut, "           re-commit a defect fix with a Spec-Exempt: trailer or")
	fmt.Fprintln(errOut, "           non-feat: prefix, or "+bypass)
	return fmt.Errorf("push blocked — %d unattested commit(s)", len(unmarked))
}
