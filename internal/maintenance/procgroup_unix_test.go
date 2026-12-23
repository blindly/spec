//go:build unix

package maintenance

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blindly/spec/internal/testutil"
)

// A probe timing out must take its whole process group: a backgrounded
// helper cannot outlive the timeout that reported it (review finding on
// FEAT-121 — CommandContext alone kills only the direct child).
func TestProbeTimeoutKillsProcessGroup(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml",
		"agent_timeout: 1\nprobes: [sh -c 'sleep 60 & echo $! > orphan.pid; wait']\n")
	var out, errs bytes.Buffer
	if err := CmdProbe(context.Background(), &out, &errs); err != nil {
		t.Fatalf("probe: %v\n%s\n%s", err, &out, &errs)
	}
	if !strings.Contains(errs.String(), "timed out after 1s") {
		t.Fatalf("probe did not report timeout: %q", errs.String())
	}
	data, err := os.ReadFile(filepath.Join(st.Root, "orphan.pid"))
	if err != nil {
		t.Fatalf("probe did not record background pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("orphan.pid = %q: %v", data, err)
	}
	// A killed process can linger as a zombie until reaped; poll briefly.
	waitForProcessDeath(t, pid, "background child")
}

// A probe whose leader exits while a backgrounded child keeps the output
// pipes hits WaitDelay, not the context timeout — the group must still be
// reaped (second half of the FEAT-121 review finding).
func TestProbeWaitDelayKillsProcessGroup(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml",
		"agent_timeout: 60\nprobes: [sh -c 'sleep 60 & echo $! > orphan.pid']\n")
	var out, errs bytes.Buffer
	if err := CmdProbe(context.Background(), &out, &errs); err != nil {
		t.Fatalf("probe: %v\n%s\n%s", err, &out, &errs)
	}
	if !strings.Contains(errs.String(), "killed process group") {
		t.Fatalf("probe did not report descendant kill: %q", errs.String())
	}
	data, err := os.ReadFile(filepath.Join(st.Root, "orphan.pid"))
	if err != nil {
		t.Fatalf("probe did not record background pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("orphan.pid = %q: %v", data, err)
	}
	waitForProcessDeath(t, pid, "background child")
}

// waitForProcessDeath polls for a killed process to be reaped, since it can
// linger briefly as a zombie.
func waitForProcessDeath(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("%s %d still alive after probe finished (err=%v)", what, pid, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
