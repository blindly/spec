package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
)

func TestAdapterArgvWithStructuredOptions(t *testing.T) {
	s := config.AgentSettings{Name: "freehand", Model: "m", Effort: "high",
		ModelSetting: config.AgentSetting{Key: "model"}, EffortSetting: config.AgentSetting{Key: "effort"}}
	argv, err := AdapterArgvWithStructuredOptions(s, KnownAdapters["freehand"])
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "--model m") || !strings.Contains(joined, "--effort high") {
		t.Fatalf("argv = %v", argv)
	}
	s = config.AgentSettings{Name: "codex", Effort: "high", EffortSetting: config.AgentSetting{Key: "effort"}}
	if _, err := AdapterArgvWithStructuredOptions(s, KnownAdapters["codex"]); err == nil || !strings.Contains(err.Error(), "does not support structured effort") {
		t.Fatalf("codex effort error = %v", err)
	}
}

func TestEnvironment(t *testing.T) {
	if env, err := Environment("/x", nil, nil, nil); err != nil || env != nil {
		t.Fatalf("nil grants = %v, %v", env, err)
	}
	secrets := map[string]string{"secret_key": "s3cret"}
	env, err := Environment("/x", []string{"FOO=secret_key", "BAR"}, secrets, func(v string) string { return v })
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range env {
		if e == "FOO=s3cret" {
			found = true
		}
		if strings.HasPrefix(e, "PATH") || strings.HasPrefix(e, "HOME") {
			continue
		}
	}
	if !found {
		t.Fatalf("env missing injected secret: %v", env)
	}
	if _, err := Environment("/x", []string{"FOO=missing"}, secrets, func(v string) string { return v }); err == nil {
		t.Fatal("undefined secret should error")
	}
	if _, err := Environment("/x", []string{"1BAD=x"}, secrets, func(v string) string { return v }); err == nil {
		t.Fatal("invalid name should error")
	}
}

func TestRunDelivery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "agent.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat > /dev/null\nprintf 'ok\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &Agent{Name: "fake", Argv: []string{"sh", script, "{prompt}"}}
	old := MaxArgBytes
	defer func() { MaxArgBytes = old }()
	MaxArgBytes = 4
	if out, err := a.Run("hello", dir, 30); err != nil || out != "ok\n" {
		t.Fatalf("stdin fallback: out=%q err=%v", out, err)
	}
	MaxArgBytes = 1024
	if out, err := a.Run("hello", dir, 30); err != nil || out != "ok\n" {
		t.Fatalf("argv delivery: out=%q err=%v", out, err)
	}
	cat := &Agent{Name: "cat", Argv: []string{"cat", "{prompt-file}"}}
	if out, err := cat.Run("file-prompt", dir, 30); err != nil || out != "file-prompt" {
		t.Fatalf("prompt-file delivery: out=%q err=%v", out, err)
	}
}
