package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/cmddoc"
)

func TestHelpNewTeachesCraft(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"help", "new"}, &out, &errOut); code != 0 {
		t.Fatalf("help new exited %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{
		"Writing craft",
		"acceptance criteria",
		"works correctly",
		"Addresses:",
		"covers:",
		"spec help writing",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("help new missing %q:\n%s", want, text)
		}
	}
}

func TestHelpWritingTopic(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"help", "writing"}, &out, &errOut); code != 0 {
		t.Fatalf("help writing exited %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{
		"verifiable acceptance criteria",
		"retry works correctly",
		"Addresses:",
		"covers:",
		"draft",
		"accept",
		"implemented",
		"human",
	} {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
			t.Errorf("help writing missing %q:\n%s", want, text)
		}
	}
}

// The writing guide must not shadow a command and is advertised in usage.
func TestWritingTopicRegistered(t *testing.T) {
	if _, ok := cmddoc.CommandDocByName["writing"]; ok {
		t.Fatal("writing must be a topic, not a command")
	}
	if _, ok := cmddoc.TopicDocByName["writing"]; !ok {
		t.Fatal("writing topic not registered")
	}
	if !strings.Contains(cmddoc.Usage, "spec help writing") {
		t.Fatal("usage should advertise spec help writing")
	}
}
