package maintenance

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/blindly/spec/internal/testutil"
)

func probeNeedsShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell fixtures")
	}
}

type probeWriterFunc func([]byte) (int, error)

func (f probeWriterFunc) Write(p []byte) (int, error) { return f(p) }

func TestProbeStreamsFromRootInOrder(t *testing.T) {
	probeNeedsShell(t)
	st := testutil.SetupFiles(t)
	t.Setenv("PROBE_TEST_ENV", "inherited")
	testutil.WriteFile(t, st, "match.status", "")
	testutil.WriteFile(t, st, "nested/cwd", "")
	if err := os.Chdir(filepath.Join(st.Root, "nested")); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(st.Root)
	if err != nil {
		t.Fatal(err)
	}

	// Wait for a file written by the test only after both streams have been
	// observed. A runner that buffers either stream until exit cannot pass.
	testutil.WriteFile(t, st, "status.sh", `printf 'cwd=%s env=%s\n' "$(pwd -P)" "$PROBE_TEST_ENV"
printf '<%s>\n' "$@"
printf 'stderr ready\n' >&2
printf 'stdout ready\n'
while [ ! -f release ]; do sleep 0.02; done
printf 'first finished\n'
`)
	const first = "sh status.sh 'two words' *.status $PROBE_TEST_ENV >"
	const second = "sh -c 'echo second'"
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_env: [PATH]\nprobes: ["+first+", "+second+"]\n")

	var out, errs bytes.Buffer
	watch := func(buf *bytes.Buffer, marker string, ready chan struct{}) io.Writer {
		return probeWriterFunc(func(p []byte) (int, error) {
			n, err := buf.Write(p)
			if ready != nil && strings.Contains(buf.String(), marker) {
				close(ready)
				ready = nil
			}
			return n, err
		})
	}
	stdoutReady, stderrReady := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	stdout, stderr := watch(&out, "stdout ready\n", stdoutReady), watch(&errs, "stderr ready\n", stderrReady)
	go func() { done <- CmdProbe(ctx, stdout, stderr) }()
	for stdoutReady != nil || stderrReady != nil {
		select {
		case <-stdoutReady:
			stdoutReady = nil
		case <-stderrReady:
			stderrReady = nil
		case err := <-done:
			t.Fatalf("probe finished before both streams were observed: %v\nstdout: %s\nstderr: %s", err, &out, &errs)
		case <-ctx.Done():
			t.Fatalf("waiting for streams: %v (probe returned %v)", ctx.Err(), <-done)
		}
	}
	if err := os.WriteFile(filepath.Join(st.Root, "release"), nil, 0o644); err != nil {
		cancel()
		<-done
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	want := "── " + first + "\ncwd=" + root + " env=inherited\n<two words>\n<*.status>\n<$PROBE_TEST_ENV>\n<>>\nstdout ready\nfirst finished\n── " + second + "\nsecond\n"
	if out.String() != want || errs.String() != "stderr ready\n" {
		t.Fatalf("stdout = %q, want %q\nstderr = %q", &out, want, &errs)
	}
}

func TestProbeConfigPrecedence(t *testing.T) {
	probeNeedsShell(t)
	st := testutil.SetupFiles(t)
	for _, tc := range []struct{ name, repo, global, want string }{
		{"absent", "", "", "No probes configured (set `probes: [cmd, ...]` in config).\n"},
		{"global inherited", "", "probes: [sh -c 'echo global']\n", "── sh -c 'echo global'\nglobal\n"},
		{"repo replaces", "probes: [sh -c 'echo repo',]\n", "probes: [sh -c 'echo global']\n", "── sh -c 'echo repo'\nrepo\n"},
		{"empty overrides", "probes: []\n", "probes: [sh -c 'echo global']\n", "No probes configured (set `probes: [cmd, ...]` in config).\n"},
		{"malformed global overridden", "probes: []\n", "probes: not-a-list\n", "No probes configured (set `probes: [cmd, ...]` in config).\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.WriteAgentConfigs(t, st, tc.repo, tc.global)
			var out, errs bytes.Buffer
			if err := CmdProbe(context.Background(), &out, &errs); err != nil || out.String() != tc.want || errs.Len() != 0 {
				t.Fatalf("probe: %v\nstdout: %q (want %q)\nstderr: %q", err, &out, tc.want, &errs)
			}
		})
	}
}

func TestProbeRejectsMalformedConfigBeforeRunning(t *testing.T) {
	st := testutil.SetupFiles(t)
	for _, tc := range []struct{ name, value, want string }{
		{"quote", "[sh -c 'touch ran', echo 'unterminated]", "unterminated single quote"},
		{"empty command", "[sh -c 'touch ran', '']", "non-empty executable"},
		{"nul", "[sh -c 'touch ran', echo a\x00b]", "NUL byte"},
		{"wrong list syntax", "[sh -c 'touch ran'", "inline list of commands"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.WriteFile(t, st, ".spec/config.yml", "probes: "+tc.value+"\n")
			var out bytes.Buffer
			err := CmdProbe(context.Background(), &out, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "probes:") || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
				t.Fatalf("probe: %v\nstdout: %q", err, &out)
			}
			if _, err := os.Stat(filepath.Join(st.Root, "ran")); !os.IsNotExist(err) {
				t.Fatalf("an earlier probe ran: stat = %v", err)
			}
		})
	}
}

func TestProbeConfigAndRepoErrors(t *testing.T) {
	t.Run("unreadable config", func(t *testing.T) {
		st := testutil.SetupFiles(t)
		path := filepath.Join(st.Root, ".spec", "config.yml")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := CmdProbe(context.Background(), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "read spec config") {
			t.Fatalf("probe: %v", err)
		}
	})
	t.Run("outside repo", func(t *testing.T) {
		old, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chdir(old); err != nil {
				t.Error(err)
			}
		})
		if err := CmdProbe(context.Background(), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "not in a spec-managed repository") {
			t.Fatalf("probe: %v", err)
		}
	})
}

func TestProbeExitAndTimeoutAreInformational(t *testing.T) {
	probeNeedsShell(t)
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_timeout: 1\nprobes: [sh -c 'exit 7', sleep 30, sh -c 'echo later']\n")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out, errs bytes.Buffer
	if err := CmdProbe(ctx, &out, &errs); err != nil {
		t.Fatalf("probe: %v\n%s\n%s", err, &out, &errs)
	}
	if want := "── sh -c 'exit 7'\n── sleep 30\n── sh -c 'echo later'\nlater\n"; out.String() != want {
		t.Fatalf("stdout = %q, want %q", &out, want)
	}
	if want := "probe \"sh -c 'exit 7'\": exit status 7\nprobe \"sleep 30\": timed out after 1s\n"; errs.String() != want {
		t.Fatalf("stderr = %q, want %q", &errs, want)
	}
}

func TestProbeStartFailureContinuesButFailsInvocation(t *testing.T) {
	probeNeedsShell(t)
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "probes: [./missing-probe, sh -c 'echo later']\n")
	var out, errs bytes.Buffer
	err := CmdProbe(context.Background(), &out, &errs)
	if err == nil || !strings.Contains(err.Error(), "could not start") {
		t.Fatalf("probe: %v", err)
	}
	if !strings.Contains(errs.String(), `probe "./missing-probe" could not start:`) || !strings.HasSuffix(out.String(), "\nlater\n") {
		t.Fatalf("stdout: %q\nstderr: %q", &out, &errs)
	}
}

func TestProbeCancellationStopsList(t *testing.T) {
	probeNeedsShell(t)
	st := testutil.SetupFiles(t)
	testutil.WriteFile(t, st, ".spec/config.yml", "probes: [sh -c 'echo started; exec sleep 30', sh -c 'echo later']\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	w := probeWriterFunc(func(p []byte) (int, error) {
		n, err := out.Write(p)
		if strings.Contains(out.String(), "\nstarted\n") {
			cancel()
		}
		return n, err
	})
	if err := CmdProbe(ctx, w, io.Discard); !errors.Is(err, context.Canceled) || strings.Contains(out.String(), "later") || !strings.HasSuffix(out.String(), "\nstarted\n") {
		t.Fatalf("probe: %v\nstdout: %q", err, &out)
	}
	out.Reset()
	if err := CmdProbe(ctx, &out, io.Discard); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("pre-canceled probe: %v\nstdout: %q", err, &out)
	}
}

func TestProbeOutputErrors(t *testing.T) {
	probeNeedsShell(t)
	st := testutil.SetupFiles(t)
	broken := errors.New("broken output")
	fail := probeWriterFunc(func([]byte) (int, error) { return 0, broken })
	failAfterHeading := probeWriterFunc(func(p []byte) (int, error) {
		if bytes.HasPrefix(p, []byte("── ")) {
			return len(p), nil
		}
		return 0, broken
	})
	for _, tc := range []struct {
		name, probes string
		out, errs    io.Writer
	}{
		{"guidance", "[]", fail, io.Discard},
		{"heading", "[sh -c 'touch ran']", fail, io.Discard},
		{"child stdout", "[sh -c 'echo child; exit 7']", failAfterHeading, io.Discard},
		{"child stderr", "[sh -c 'echo child >&2; exit 7']", io.Discard, fail},
		{"outcome diagnostic", "[sh -c 'exit 7']", io.Discard, fail},
		{"start diagnostic", "[./missing-probe]", io.Discard, fail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.WriteFile(t, st, ".spec/config.yml", "probes: "+tc.probes+"\n")
			if err := CmdProbe(context.Background(), tc.out, tc.errs); !errors.Is(err, broken) {
				t.Fatalf("probe: %v, want %v", err, broken)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(st.Root, "ran")); !os.IsNotExist(err) {
		t.Fatalf("probe ran after heading write failed: stat = %v", err)
	}
}
