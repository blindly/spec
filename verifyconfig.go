package main

import (
	config "github.com/blindly/spec/internal/config"
)

// Read the verify value and its continuation lines without changing the
// flat config parser used by the other command lists.
func readVerifyConfig(path string, lines []string, start int) ([]verifyCheck, int, *configIssue) {
	checks, end, issue := config.ReadVerifyConfig(path, lines, start)
	return checks, end, (*configIssue)(issue)
}

func formatVerifyConfig(checks []verifyCheck) string {
	return config.FormatVerifyChecks(checks)
}
