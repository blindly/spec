package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmddoc"
)

// Topics must never shadow commands: command lookup wins, topics are a
// fallback, and unknown arguments mention the available guides.
func TestHelpResolutionOrder(t *testing.T) {
	for _, d := range cmddoc.TopicDocs {
		if _, ok := cmddoc.CommandDocByName[d.Name]; ok {
			t.Errorf("topic %q shadows a command — rename it", d.Name)
		}
	}

	var out, errOut bytes.Buffer
	if code := run([]string{"help", "hooks"}, &out, &errOut); code != 0 {
		t.Fatalf("help hooks exited %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), ".spec/hooks/") {
		t.Error("help hooks should explain the repo-owned hook override mechanism")
	}
	if !strings.Contains(out.String(), "spec hook pre-push") {
		t.Error("help hooks should show the delegation interface")
	}

	out.Reset()
	if code := run([]string{"help", "skills"}, &out, &errOut); code != 0 {
		t.Fatalf("help skills exited %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), ".spec/skills/") {
		t.Error("help skills should explain repo skills")
	}
	if !strings.Contains(out.String(), "patterns") {
		t.Error("help skills should name the managed operational patterns skill")
	}

	// A command still resolves as its usage block, not a topic.
	out.Reset()
	if code := run([]string{"help", "sync"}, &out, &errOut); code != 0 {
		t.Fatalf("help sync exited %d", code)
	}
	if !strings.HasPrefix(out.String(), "  spec sync") {
		t.Error("help sync should print the command usage block")
	}

	// Unknown arguments are errors that name the topics.
	out.Reset()
	errOut.Reset()
	if code := run([]string{"help", "nosuchthing"}, &out, &errOut); code == 0 {
		t.Fatal("help nosuchthing should exit nonzero")
	}
	if !strings.Contains(errOut.String(), "hooks") || !strings.Contains(errOut.String(), "skills") {
		t.Error("unknown-topic error should list available guides")
	}
}

// The main usage output advertises the guides so users can find them.
func TestUsageAdvertisesTopics(t *testing.T) {
	if !strings.Contains(cmddoc.Usage, "spec help hooks") {
		t.Error("usage should advertise spec help hooks")
	}
	for _, d := range cmddoc.TopicDocs {
		if !strings.Contains(cmddoc.Usage, "spec help "+d.Name) {
			t.Errorf("usage should advertise spec help %s", d.Name)
		}
	}
}

// Guides cite real mechanisms: the interface commands they mention must
// exist so documentation cannot drift ahead of the binary.
func TestTopicGuidesCiteRealCommands(t *testing.T) {
	for _, citation := range []string{"spec sync", "spec precheck", "spec push"} {
		cmd := strings.TrimPrefix(citation, "spec ")
		if _, ok := commands[cmd]; !ok {
			t.Errorf("guides cite %q but %q is not a command", citation, cmd)
		}
	}
}
