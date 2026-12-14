package agent

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// ModelCatalog describes how to list one adapter's model catalog. Local
// catalogs are safe to query during spec check; non-local ones are
// suggest-only.
type ModelCatalog struct {
	Args  []string
	Local bool
}

// ModelCatalogs lists the adapters with a verifiable read-only model listing.
var ModelCatalogs = map[string]ModelCatalog{
	"freehand": {Args: []string{"models"}, Local: true},
	// The account catalog is suggest-only. Don't start or contact a daemon.
	"devin": {Args: []string{"models", "--process-model", "in-process"}},
}

// DiscoverModels runs a verified read-only listing. It does not sync
// catalogs or inspect credentials; Devin's CLI queries its own account API.
func DiscoverModels(name string) ([]string, error) {
	catalog, ok := ModelCatalogs[name]
	if !ok {
		return nil, nil
	}
	const timeout = 5 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, catalog.Args...)
	// Bound the wait for output even if a child inherits the output pipes.
	cmd.WaitDelay = 100 * time.Millisecond
	data, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		return nil, err
	}
	models := ParseModels(name, string(data))
	if name == "devin" && len(models) == 0 {
		return nil, fmt.Errorf("no model UIDs in catalog output")
	}
	return models, nil
}

// Devin's rows are indented and start with a UID column followed by a display
// name. Headers and the footer are unindented; `aliases:` is not a UID.
var devinModelRow = regexp.MustCompile(`^[ \t]+([A-Za-z0-9][A-Za-z0-9._/-]*)[ \t]+[^ \t\r]`)

// ParseModels extracts model identifiers from one adapter's catalog output.
func ParseModels(name, data string) []string {
	var models []string
	seen := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		var model string
		if name == "devin" {
			if match := devinModelRow.FindStringSubmatch(line); match != nil {
				model = match[1]
			}
		} else if fields := strings.Fields(line); len(fields) > 0 {
			model = fields[0]
		}
		if model != "" && !seen[model] {
			seen[model] = true
			models = append(models, model)
		}
	}
	return models
}
