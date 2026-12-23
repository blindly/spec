package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestReadVerifyConfigParsesForms(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		want  []VerifyCheck
	}{
		{
			name:  "inline list",
			lines: []string{"verify: [true, {command: go test, paths: [src/**, web/*.go]}]"},
			want: []VerifyCheck{
				{Command: "true"},
				{Command: "go test", Paths: []string{"src/**", "web/*.go"}},
			},
		},
		{
			name: "block list",
			lines: []string{
				"verify:",
				"  - go vet ./...",
				"  - command: go test ./...",
				"    paths:",
				"      - '**/*.go'",
			},
			want: []VerifyCheck{
				{Command: "go vet ./..."},
				{Command: "go test ./...", Paths: []string{"**/*.go"}},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, end, issue := ReadVerifyConfig("config.yml", tc.lines, 0)
			if issue != nil {
				t.Fatalf("unexpected issue: %v", issue)
			}
			if end != len(tc.lines) {
				t.Fatalf("end = %d, want %d", end, len(tc.lines))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestReadVerifyConfigRejectsBadInput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"not a list", []string{"verify: true"}, "expected [...]"},
		{"empty command", []string{`verify: [""]`}, "must not be empty"},
		{"missing paths", []string{"verify:", "  - command: true"}, "nonempty paths list"},
		{"absolute path", []string{"verify: [{command: true, paths: [/root/**]}]"}, "repository-relative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, issue := ReadVerifyConfig("config.yml", tc.lines, 0)
			if issue == nil || !strings.Contains(issue.Msg, tc.want) {
				t.Fatalf("issue = %v, want substring %q", issue, tc.want)
			}
		})
	}
}

func TestFormatVerifyChecksRoundTrip(t *testing.T) {
	checks := []VerifyCheck{
		{Command: "true"},
		{Command: "go test ./...", Paths: []string{"src/**"}},
	}
	formatted := FormatVerifyChecks(checks)
	got, _, issue := ReadVerifyConfig("config.yml", []string{"verify: " + formatted}, 0)
	if issue != nil {
		t.Fatalf("round trip: %v", issue)
	}
	if !reflect.DeepEqual(got, checks) {
		t.Fatalf("round trip got %#v, want %#v", got, checks)
	}
}

func TestGlobsOverlap(t *testing.T) {
	for _, tc := range []struct {
		a, b          string
		literal, want bool
	}{
		{"*.go", "main.go", true, true},
		{"*.go", "src/main.go", true, false},
		{"**/*.go", "src/deep/file.go", true, true},
		{"src/**/main.go", "src/*/*.go", false, true},
		{"src/**/main.go", "web/**", false, false},
	} {
		if got := GlobsOverlap(strings.Split(tc.a, "/"), strings.Split(tc.b, "/"), tc.literal); got != tc.want {
			t.Errorf("%q vs %q (literal=%v): got %v, want %v", tc.a, tc.b, tc.literal, got, tc.want)
		}
	}
}

func TestSelectVerifyChecks(t *testing.T) {
	checks := []VerifyCheck{
		{Command: "all"},
		{Command: "go", Paths: []string{"**/*.go"}},
		{Command: "docs", Paths: []string{"docs/**"}},
	}
	selected, mapped := SelectVerifyChecks(checks, []string{"src/main.go"}, false)
	want := []bool{true, true, false}
	if !reflect.DeepEqual(selected, want) || !mapped {
		t.Fatalf("selected = %v mapped = %v, want %v true", selected, mapped, want)
	}
}

func TestVerifyListFormsAndEmptyOverrides(t *testing.T) {
	root, write := listConfigFiles(t)
	flow := `verify: ['echo task: done # literal', {command: go test, paths: ['src/**', 'web/*.go']}] # flow`
	block := `verify:
  - 'echo task: done # literal' # scalar command

  # mapped check
  - command: go test
    paths:
      - 'src/**'
      - 'web/*.go' # path`
	want := []VerifyCheck{{Command: "echo task: done # literal"}, {Command: "go test", Paths: []string{"src/**", "web/*.go"}}}
	for _, value := range []string{flow, block} {
		for _, files := range [][2]string{{"", value}, {value, "verify: [echo global]"}} {
			write(files[0], files[1])
			cfg := LoadConfig(root)
			if cfg.VerifyErr != nil || !reflect.DeepEqual(cfg.Verify, want) {
				t.Fatalf("got %#v, %v, want %#v", cfg.Verify, cfg.VerifyErr, want)
			}
		}
	}
	for _, value := range []string{"verify: []", "verify: # bare", "verify: null", "verify: ~"} {
		write(value+"\n", block)
		cfg := LoadConfig(root)
		wantErr := value == "verify: null" || value == "verify: ~"
		if len(cfg.Verify) != 0 || (cfg.VerifyErr != nil) != wantErr {
			t.Errorf("%s: %#v, %v", value, cfg.Verify, cfg.VerifyErr)
		}
	}
}
