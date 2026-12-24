//go:build unix

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/blindly/spec/internal/testutil"
)

func TestTuiStreamsFromRepoRootWithoutTimeout(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".xdg/spec/config.yml", "tui: ./not-the-repo-dashboard\n")
	testutil.WriteFile(t, st, ".spec/config.yml", `agent_timeout: 1
tui: ./"dash board" 'two words # literal' "another pair" $HOME *
`)
	script := filepath.Join(st.Root, "dash board")
	if err := os.WriteFile(script, []byte(`#!/bin/sh
printf '%s\n' "$PWD" "$@"
printf 'ready on stderr\n' >&2
sleep 2
IFS= read -r reply || exit 88
printf 'received %s\n' "$reply"
exit 37
`), 0o755); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(st.Root, "nested")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd, stdin, stdout := tuiSubprocess(t, subdir)
	stderr := tuiOutputPipe(t, &cmd.Stderr)
	startTui(t, cmd, stdin)
	for _, line := range []string{st.Root, "two words # literal", "another pair", "$HOME", "*"} {
		assertTuiLine(t, stdout, line)
	}
	assertTuiLine(t, stderr, "ready on stderr")
	if _, err := io.WriteString(stdin, "from spec stdin\n"); err != nil {
		t.Fatal(err)
	}
	assertTuiLine(t, stdout, "received from spec stdin")
	assertTuiExit(t, cmd, 37)
}

func TestTuiLaunchesGlobalDefault(t *testing.T) {
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".xdg/spec/config.yml", "tui: sh -c 'exit 0'\n")
	var out, errs bytes.Buffer
	if got := run([]string{"tui"}, &out, &errs); got != 0 || out.Len() != 0 || errs.Len() != 0 {
		t.Fatalf("tui exited %d, stdout %q, stderr %q", got, &out, &errs)
	}
}

func TestTuiForegroundInterrupt(t *testing.T) {
	for _, tc := range []struct {
		mode string
		code int
	}{{"default", 130}, {"handle", 42}} {
		t.Run(tc.mode, func(t *testing.T) {
			st := testutil.SetupFiles(t)
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			// Start a second test process as the dashboard. It reports its
			// process group only after its SIGINT handling is ready.
			command := fmt.Sprintf(`tui: %q -test.run=^TestTuiProcess$ -- %s`, exe, tc.mode)
			testutil.WriteFile(t, st, ".spec/config.yml", command+"\n")
			cmd, stdin, stdout := tuiSubprocess(t, st.Root)
			// Isolate the launcher and dashboard from the test runner, not
			// from each other. Group SIGINT models a terminal's Ctrl-C.
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			startTui(t, cmd, stdin)
			assertTuiLine(t, stdout, strconv.Itoa(cmd.Process.Pid))
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
				t.Fatal(err)
			}
			if tc.mode == "handle" {
				assertTuiLine(t, stdout, "dashboard received SIGINT")
				// Let the dashboard finish cleanup after the signal. The
				// launcher's status must be the dashboard's, not 130.
				if _, err := io.WriteString(stdin, "finish cleanup\n"); err != nil {
					t.Fatal(err)
				}
			}
			assertTuiExit(t, cmd, tc.code)
		})
	}
}

func TestTuiProcess(t *testing.T) {
	if os.Getenv("SPEC_TEST_TUI_PROCESS") != "1" {
		return
	}
	switch os.Args[len(os.Args)-1] {
	case "tui":
		os.Args = []string{os.Args[0], "tui"}
		main()
	case "default":
		fmt.Println(syscall.Getpgrp())
		// Block on the input pipe until interrupted (or test cleanup).
		_, _ = io.Copy(io.Discard, os.Stdin)
	case "handle":
		interrupts := make(chan os.Signal, 1)
		signal.Notify(interrupts, os.Interrupt)
		fmt.Println(syscall.Getpgrp())
		select {
		case <-interrupts:
			fmt.Println("dashboard received SIGINT")
		case <-time.After(10 * time.Second):
			os.Exit(99)
		}
		if line, _ := bufio.NewReader(os.Stdin).ReadString('\n'); line == "finish cleanup\n" {
			os.Exit(42)
		}
		os.Exit(98)
	default:
		t.Fatal("unrecognized tui test process mode")
	}
}

func tuiSubprocess(t *testing.T, dir string) (*exec.Cmd, io.WriteCloser, *bufio.Reader) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestTuiProcess$", "--", "tui")
	cmd.Env = append(os.Environ(), "SPEC_TEST_TUI_PROCESS=1")
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	return cmd, stdin, tuiOutputPipe(t, &cmd.Stdout)
}

func tuiOutputPipe(t *testing.T, stream *io.Writer) *bufio.Reader {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	if err := r.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	*stream = w
	return bufio.NewReader(r)
}

func startTui(t *testing.T, cmd *exec.Cmd, stdin io.WriteCloser) {
	t.Helper()
	if err := cmd.Start(); err != nil {
		stdin.Close()
		t.Fatal(err)
	}
	// After start the launcher owns the write ends of its output pipes.
	cmd.Stdout.(*os.File).Close()
	if cmd.Stderr != os.Stderr {
		cmd.Stderr.(*os.File).Close()
	}
	t.Cleanup(func() {
		stdin.Close()
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
}

func assertTuiLine(t *testing.T, r *bufio.Reader, want string) {
	t.Helper()
	if line, err := r.ReadString('\n'); err != nil || line != want+"\n" {
		t.Fatalf("dashboard output: got %q (%v), want %q", line, err, want)
	}
}

func assertTuiExit(t *testing.T, cmd *exec.Cmd, want int) {
	t.Helper()
	err := cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != want {
		t.Fatalf("launcher exit = %v, want exit status %d", err, want)
	}
}
