package repofixture

import (
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func DriftedSpec(t *testing.T) (spec.Store, spec.Spec, func(string)) {
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "reviewed", "app.go")
	testutil.WriteFile(t, st, "app.go", "package app // old behavior\n")
	commit("init")
	testutil.WriteFile(t, st, "app.go", "package app // NEW behavior\n")
	commit("change behavior")
	return st, s, commit
}

// ReviewRepo builds a git repo with one committed spec covering app.go, the
// fake agent configuration, and one committed version of app.go — a clean
// tree ready for working-tree changes. Returns the spec, a commit function,
// and the fake agent's prompt file.
func ReviewRepo(t *testing.T, output, configKey string) (spec.Store, spec.Spec, func(msg string), string) {
	t.Helper()
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	s := testutil.LiveFeature(t, st, "greeting", "app.go")
	promptFile := testutil.FakeReviewResponse(t, st, output, configKey)
	testutil.WriteFile(t, st, "app.go", "package app // v1\n")
	commit("init")
	return st, s, commit, promptFile
}
