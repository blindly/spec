package cmdreview

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// OnlyLowFindings checks the reviewer output in the saved report. Failure to
// read or confidently classify the report leaves the findings blocking.
func (r ReviewResult) OnlyLowFindings(root string) bool {
	if !r.Findings || r.ReportPath == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.ReportPath)))
	if err != nil {
		return false
	}
	_, output, ok := strings.Cut(string(data), reviewOutputMarker)
	return ok && onlyLowFindings(output)
}

func reviewOutputLines(output string) []string {
	return strings.Split(strings.TrimRightFunc(output, unicode.IsSpace), "\n")
}

var verdictPrefix = regexp.MustCompile(`(?i)^verdict[ \t]*:`)

func finalReviewVerdict(lines []string) (clean, ok bool) {
	for _, line := range lines[:len(lines)-1] {
		if verdictPrefix.MatchString(strings.TrimSpace(line)) {
			return false, false
		}
	}
	return parseReviewVerdict(lines[len(lines)-1])
}

var findingHeading = regexp.MustCompile(`(?im)^###[ \t]+(?:critical|high|medium|low)\b`)

// SeverityClean reports whether a report whose final verdict is clean also
// has a body free of finding headings. A clean verdict contradicted by
// finding-like content is ambiguous and fails closed. Reports that were
// never written (clean-tree skips) have nothing that could contradict.
func (r ReviewResult) SeverityClean(root string) bool {
	if r.Findings {
		return false
	}
	if r.ReportPath == "" {
		return true
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.ReportPath)))
	if err != nil {
		return false
	}
	_, output, ok := strings.Cut(string(data), reviewOutputMarker)
	return ok && !findingHeading.MatchString(output)
}

var (
	findingLocation = regexp.MustCompile(`^[^[:space:]:][^[:cntrl:]:]*:[1-9][0-9]*$`)
	// Numbered lists and alternate issue labels or location/title lines
	// can be new findings rather than a continuation of the description.
	findingLike = regexp.MustCompile(`^(?:[0-9]+[.)][ \t]|[\p{L}][\p{L}0-9]*(?:[ \t]+[0-9]+)?[ \t]*(?::|[—–-][ \t])|[^[:space:]]+:[0-9]+(?:[ \t]|$))` +
		`|(?:^|[ \t])[^[:space:]]+:[0-9]+[ \t]*(?:[:—–]|- )`)
)

// onlyLowFindings accepts a flat list of canonical headings. Each can have
// an optional reference line and a plain explanation paragraph. Extra
// blocks, alternate finding syntax, and text outside the list are ambiguous.
func onlyLowFindings(output string) bool {
	lines := reviewOutputLines(output)
	if clean, ok := finalReviewVerdict(lines); clean || !ok {
		return false
	}
	var found, reference, prose, endOfProse bool
	for _, raw := range lines[:len(lines)-1] {
		line := strings.TrimSpace(raw)
		if line == "" {
			endOfProse = prose
			continue
		}
		if rest, ok := strings.CutPrefix(raw, "### low — "); ok {
			location, title, ok := strings.Cut(rest, " — ")
			if !ok || !findingLocation.MatchString(location) || strings.Trim(strings.TrimSpace(title), "# \t") == "" {
				return false
			}
			found, reference, prose, endOfProse = true, false, false, false
			continue
		}
		if !found || strings.HasPrefix(raw, "    ") || strings.HasPrefix(raw, "\t") {
			return false
		}
		if ref, ok := strings.CutPrefix(line, "reference:"); ok {
			if reference || prose || strings.TrimSpace(ref) == "" {
				return false
			}
			reference = true
			continue
		}
		if endOfProse || strings.ContainsRune("#>-+*`~_<|=[]\\", rune(line[0])) ||
			strings.Count(line, " — ") >= 2 || findingLike.MatchString(line) {
			return false
		}
		prose = true
	}
	return found
}
