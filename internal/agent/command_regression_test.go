package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/config"
)

func TestAgentOversizedPromptFallsBackToStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "sh")
	os.WriteFile(fake, []byte("#!/bin/sh\ncat > /dev/null\nprintf 'ok\\n'\n"), 0o755)
	ag := &Agent{Name: "fake", Argv: []string{"sh", fake, "{prompt}"}}
	// bigger than one argv entry may legally be (128 KiB) → prompt must go
	// via stdin instead of failing with E2BIG
	out, err := ag.Run(strings.Repeat("x", 200*1024), dir, 30)
	if err != nil || out != "ok\n" {
		t.Fatalf("oversized prompt: out=%q err=%v", out, err)
	}
	// a small prompt still travels in argv; stdin is left empty for the script
	out, err = ag.Run("hello", dir, 30)
	if err != nil || out != "ok\n" {
		t.Fatalf("small prompt: out=%q err=%v", out, err)
	}

	// the same stdin fallback applies under a smaller limit (e.g. Windows'
	// 32767-char command-line cap): shrink maxArgBytes and confirm delivery
	// flips to stdin, then back to argv when the prompt fits again
	probe := filepath.Join(dir, "probe.sh")
	os.WriteFile(probe, []byte("#!/bin/sh\ncat > /dev/null\nif [ -z \"$1\" ]; then printf 'stdin\\n'; else printf 'argv\\n'; fi\n"), 0o755)
	ag = &Agent{Name: "probe", Argv: []string{"sh", probe, "{prompt}"}}
	old := MaxArgBytes
	t.Cleanup(func() { MaxArgBytes = old })
	MaxArgBytes = 4
	if out, err = ag.Run("hello", dir, 30); err != nil || out != "stdin\n" {
		t.Fatalf("over-limit prompt: out=%q err=%v", out, err)
	}
	MaxArgBytes = 1024
	if out, err = ag.Run("hello", dir, 30); err != nil || out != "argv\n" {
		t.Fatalf("under-limit prompt: out=%q err=%v", out, err)
	}

	// {prompt-file} delivers via a temp file — the channel used by CLIs
	// that can't read a prompt from stdin (e.g. devin --print)
	ag = &Agent{Name: "cat", Argv: []string{"cat", "{prompt-file}"}}
	if out, err = ag.Run("file-prompt", dir, 30); err != nil || out != "file-prompt" {
		t.Fatalf("prompt-file delivery: out=%q err=%v", out, err)
	}
}

// stdin can't carry the prompt for devin/aider/vibe — their adapters must
// keep a {prompt-file} channel; gemini must keep the flag fused to {prompt}
// so an oversized prompt degrades to stdin instead of a dangling -p.
func TestAdapterPromptChannels(t *testing.T) {
	for _, name := range []string{"devin", "aider", "vibe"} {
		found := false
		for _, arg := range KnownAdapters[name] {
			found = found || strings.Contains(arg, "{prompt-file}")
		}
		if !found {
			t.Fatalf("adapter %s lost its {prompt-file} channel", name)
		}
	}
	if got := KnownAdapters["gemini"]; len(got) != 2 || !strings.Contains(got[1], "={prompt}") {
		t.Fatalf("gemini prompt must stay fused to its flag: %v", got)
	}
}

// Freehand's documented headless stdin mode is `-p -`. Keeping no prompt
// placeholder in the adapter makes spec deliver every prompt on stdin.
func TestFreehandAdapterUsesHeadlessStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake freehand")
	}
	argv := KnownAdapters["freehand"]
	if len(argv) != 3 || argv[0] != "freehand" || argv[1] != "-p" || argv[2] != "-" {
		t.Fatalf("freehand adapter argv = %v", argv)
	}
	for _, arg := range argv {
		if strings.Contains(arg, "{prompt}") || strings.Contains(arg, "{prompt-file}") {
			t.Fatalf("freehand adapter must use stdin, not prompt substitution: %v", argv)
		}
	}
	if _, err := Resolve(config.Config{Agent: "nosuchagent"}); err == nil || !strings.Contains(err.Error(), "freehand") {
		t.Fatalf("unknown-agent error should name freehand: %v", err)
	}

	bin := t.TempDir()
	fake := filepath.Join(bin, "freehand")
	script := "#!/bin/sh\n[ \"$1\" = -p ] && [ \"$2\" = - ] || exit 2\ncat\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ag, err := Resolve(config.Config{Agent: "freehand"})
	if err != nil || ag == nil {
		t.Fatalf("resolve freehand: %v", err)
	}
	out, err := ag.Run("prompt on stdin", t.TempDir(), 10)
	if err != nil || out != "prompt on stdin" {
		t.Fatalf("freehand stdin delivery: out=%q err=%v", out, err)
	}
}

func TestBodyFromAgentOutput(t *testing.T) {
	withFM := "---\nid: X\n---\n\n# T\n\nbody\n"
	if got := Body(withFM); !strings.Contains(got, "# T") || strings.Contains(got, "---") {
		t.Fatalf("frontmatter not stripped: %q", got)
	}
	fenced := "```markdown\n# T\n\nbody\n```\n"
	if got := Body(fenced); strings.Contains(got, "```") {
		t.Fatalf("fence not stripped: %q", got)
	}
	prose := "I'll explore the repository first.\n\nLet me check.\n\n# Real Spec\n\nbody\n"
	if got := Body(prose); strings.HasPrefix(got, "I'll") || !strings.HasPrefix(got, "# Real Spec") {
		t.Fatalf("preamble not stripped: %q", got)
	}
	glued := "I'll explore the repository first.# Real Spec\n\nbody\n"
	if got := Body(glued); !strings.HasPrefix(got, "# Real Spec") {
		t.Fatalf("glued preamble not stripped: %q", got)
	}
}

func TestSkillDocFromAgentOutput(t *testing.T) {
	doc := "---\nname: tidy\ndescription: tidies\n---\n\n# Tidy\n\nbody\n"
	if got := SkillDoc(doc); got != strings.TrimSpace(doc) {
		t.Fatalf("clean doc changed: %q", got)
	}
	wrapped := "Here's the improved skill:\n```markdown\n" + doc + "```\n"
	if got := SkillDoc(wrapped); got != strings.TrimSpace(doc) {
		t.Fatalf("narration/fence not stripped: %q", got)
	}
	// a doc ending in its own fenced block keeps it — the fences balance
	endsFenced := "---\nname: x\ndescription: d\n---\n\n# X\n\n```sh\nspec check\n```\n"
	if got := SkillDoc(endsFenced); got != strings.TrimSpace(endsFenced) {
		t.Fatalf("trailing code block eaten: %q", got)
	}
}
