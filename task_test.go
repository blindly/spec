package main

import (
	"io"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/testutil/repofixture"
)

func TestTaskRejectsEmptyKindFlag(t *testing.T) {
	st := repofixture.Setup(t)
	for _, flag := range [][]string{{"--kind="}, {"--kind", ""}} {
		args := append([]string{"task"}, flag...)
		args = append(args, "Fix parser")
		err := commands["new"](args, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "--kind requires") {
			t.Errorf("new with %q: got %v, want a --kind usage error", flag, err)
		}
	}
	if st.Get("TASK-001") != nil {
		t.Fatal("invalid flag created a task")
	}
}
