package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
)

func WriteFakeClaude(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake Claude")
	}
	bin := QuietPATH(t)
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// FakeApplyAgent installs a shell agent that reads the apply prompt on stdin,
// and for spec ids listed in $FAKE_IMPLEMENT sets status: implemented. It
// then exits with $FAKE_EXIT, or sleeps $FAKE_SLEEP seconds (to hit the
// timeout). extraConfig is appended to .spec/config.yml.
func FakeApplyAgent(t *testing.T, st spec.Store, extraConfig string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte(`#!/bin/sh
prompt=$(cat)
id=$(printf '%s\n' "$prompt" | sed -n 's/^Spec \([A-Z]*-[0-9]*\) (.*/\1/p; s/^Task \([A-Z]*-[0-9]*\) (.*/\1/p' | head -n 1)
if [ -n "$FAKE_REQUIRE_PROMPT" ] && ! printf '%s\n' "$prompt" | grep -Fq "$FAKE_REQUIRE_PROMPT"; then
  echo "fake agent prompt missing: $FAKE_REQUIRE_PROMPT" >&2
  exit 9
fi
case " $FAKE_IMPLEMENT " in *" $id "*)
  for f in specs/*/"$id"-*.md; do
    sed 's/^status: .*/status: implemented/' "$f" > "$f.t" && mv "$f.t" "$f"
  done;;
esac
[ -n "$FAKE_WRITE" ] && printf 'fake agent change\n' > "$FAKE_WRITE"
if [ "$FAKE_COMMIT" = 1 ]; then
  git add -A && git -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm "fake agent changes" || exit 1
fi
[ -n "$FAKE_WRITE_AFTER_COMMIT" ] && printf 'uncommitted agent change\n' > "$FAKE_WRITE_AFTER_COMMIT"
echo "fake agent worked on $id"
[ -n "$FAKE_SLEEP" ] && exec sleep "$FAKE_SLEEP"
exit ${FAKE_EXIT:-0}
`), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"),
		[]byte("agent_cmd: sh "+fake+"\n"+extraConfig), 0o644)
	t.Setenv("FAKE_IMPLEMENT", "")
	t.Setenv("FAKE_REQUIRE_PROMPT", "")
	t.Setenv("FAKE_SLEEP", "")
	t.Setenv("FAKE_EXIT", "")
	t.Setenv("FAKE_COMMIT", "")
	t.Setenv("FAKE_WRITE_AFTER_COMMIT", "")
}

// FakeReviewAgent replies with output and saves the prompt it received.
func FakeReviewAgent(t *testing.T, st spec.Store, output string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir() // outside the repo so it isn't seen as a change
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	os.WriteFile(outFile, []byte(output), 0o644)
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755)
	WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	return promptFile
}

// FakeRefineAgent configures an agent that ignores its prompt and prints
// output verbatim.
func FakeRefineAgent(t *testing.T, st spec.Store, output string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	outFile := filepath.Join(st.Root, "agent-out.txt")
	os.WriteFile(outFile, []byte(output), 0o644)
	fake := filepath.Join(st.Root, "fakeagent.sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\ncat '"+outFile+"'\n"), 0o755)
	os.WriteFile(filepath.Join(st.Root, repo.ConfigDir, "config.yml"), []byte("agent_cmd: sh "+fake+"\n"), 0o644)
}

// FakeReviewResponse installs an agent_cmd that saves its prompt to a file
// in dir and emits output. Returns the prompt file path.
func FakeReviewResponse(t *testing.T, st spec.Store, output, configKey string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir() // outside the repo so it isn't seen as a change
	outFile, promptFile := filepath.Join(dir, "out.txt"), filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(outFile, []byte(output), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(dir, "agent.sh")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\ncat > '"+promptFile+"'\ncat '"+outFile+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if configKey != "" {
		WriteFile(t, st, ".spec/config.yml", configKey+": sh "+fake+"\n")
	}
	return promptFile
}

func WriteFakeFreehandModels(t *testing.T, bin string) {
	t.Helper()
	for _, name := range []string{"claude", "devin", "gemini", "codex", "aider", "opencode", "amp", "cline", "vibe"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(`not executable`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
if [ "$1" = models ]; then
  printf '%s\n' 'gpt-6.2-sol  (GPT-6.2-Sol)' 'gpt-6.1-terra  (GPT-6.1 Terra)'
  exit 0
fi
cat >/dev/null
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "freehand"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}
