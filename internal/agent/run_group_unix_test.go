//go:build unix

package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A timed-out agent must take its whole process group: a helper it
// backgrounded cannot outlive the deadline Run reported.
func TestRunTimeoutKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "orphan.pid")
	script := filepath.Join(dir, "agent.sh")
	body := "#!/bin/sh\nsleep 60 & echo $! > " + pidFile + "\nwait\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &Agent{Name: "fake", Argv: []string{"sh", script, "{prompt}"}}
	if _, err := a.Run("p", dir, 1); err == nil {
		t.Fatal("agent run should time out")
	} else {
		var te *TimeoutError
		if !errors.As(err, &te) {
			t.Fatalf("err = %v, want TimeoutError", err)
		}
	}
	waitForGroupDeath(t, readPID(t, pidFile), "agent helper")
}

// An agent whose leader exits while a backgrounded helper keeps the output
// pipes hits WaitDelay, not the deadline — the group must still be reaped.
func TestRunWaitDelayKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "orphan.pid")
	script := filepath.Join(dir, "agent.sh")
	body := "#!/bin/sh\nsleep 60 & echo $! > " + pidFile + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &Agent{Name: "fake", Argv: []string{"sh", script, "{prompt}"}}
	if _, err := a.Run("p", dir, 60); err == nil || !strings.Contains(err.Error(), "killed process group") {
		t.Fatalf("err = %v, want descendant-kill report", err)
	}
	waitForGroupDeath(t, readPID(t, pidFile), "agent helper")
}

func readPID(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("agent did not record background pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("%s = %q: %v", filepath.Base(path), data, err)
	}
	return pid
}

// waitForGroupDeath polls for a killed process to be reaped, since it can
// linger briefly as a zombie.
func waitForGroupDeath(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("%s %d still alive after Run returned (err=%v)", what, pid, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
