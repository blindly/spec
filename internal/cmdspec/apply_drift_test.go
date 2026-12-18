package cmdspec

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/testutil"
)

func TestApplyDriftReviewAutoApplyConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	for _, mode := range []string{"ask", "auto", "none"} {
		for _, opts := range []ApplyOpts{{}, {Yes: true}, {NoReview: true, Yes: true}} {
			t.Run(fmt.Sprintf("%s/%+v", mode, opts), func(t *testing.T) {
				st := testutil.SetupFiles(t)
				commit := testutil.GitInit(t, st)
				other := testutil.LiveFeature(t, st, "other", "shared.go")
				target := testutil.FeatureWithStatus(t, st, "target", "accepted")
				testutil.WriteFile(t, st, "shared.go", "package x\n")
				newBody := "# other\n\n## Summary\n\nupdated by drift review\n\n## Design\n\nd\n\n## Acceptance Criteria\n\n- [x] x\n"
				fake := filepath.Join(st.Root, "fakeagent.sh")
				script := `#!/bin/sh
prompt=$(cat)
if printf '%s\n' "$prompt" | grep -q 'You are checking whether a spec still describes'; then
printf 'VERDICT: stale\nREASON: behavior changed\n\n'
cat <<'REVIEWBODY'
` + newBody + `REVIEWBODY
exit 0
fi
printf '// edited\n' >> shared.go
for f in specs/*/` + target + `-*.md; do
  sed 's/^status: .*/status: implemented/' "$f" > "$f.t" && mv "$f.t" "$f"
done
echo applied
`
				os.WriteFile(fake, []byte(script), 0o755)
				testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\ndrift_review: "+mode+"\n")
				commit("init")
				testutil.SetTerminal(t, false)
				if _, err := runApply(nil, ApplyOpts{}, ""); err == nil || !strings.Contains(err.Error(), "--yes") {
					t.Fatalf("drift auto-apply must not bypass bare apply confirmation: %v", err)
				}

				out, err := runApply([]string{target}, opts, "")
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				got := st.Get(other.ID())
				wantApply := mode != "none" && !opts.NoReview && (mode == "auto" || opts.Yes)
				if strings.Contains(got.Body, "updated by drift review") != wantApply || (spec.MetaGet(got.Meta, "verified", "") != "") != wantApply {
					t.Fatalf("post-apply drift review should auto-apply and stamp %s:\n%s\n%s", other.ID(), out, got.Body)
				}
				if (mode == "none" || opts.NoReview) && strings.Contains(out, "against") {
					t.Fatal("disabled review launched agent")
				}
			})
		}
	}
}

func TestApplyTracksCoverage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake agent")
	}
	st := testutil.SetupFiles(t)
	commit := testutil.GitInit(t, st)
	other := testutil.LiveFeature(t, st, "other", "shared.go")
	target := testutil.FeatureWithStatus(t, st, "target", "accepted")
	testutil.WriteFile(t, st, "shared.go", "package x\n")
	// the fake agent edits shared.go and new.go, then marks the target implemented
	dir := t.TempDir()
	fake := filepath.Join(dir, "agent.sh")
	os.WriteFile(fake, []byte(`#!/bin/sh
cat > /dev/null
echo "// edited" >> shared.go
echo "package x" > new.go
for f in specs/features/`+target+`-*.md; do sed 's/^status: .*/status: implemented/' "$f" > "$f.t" && mv "$f.t" "$f"; done
`), 0o755)
	testutil.WriteFile(t, st, ".spec/config.yml", "agent_cmd: sh "+fake+"\n")
	commit("init")

	out, err := runApply([]string{target}, ApplyOpts{}, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	covers := strings.Join(st.Get(target).Field("covers"), ",")
	if !strings.Contains(covers, "shared.go") || !strings.Contains(covers, "new.go") || strings.Contains(covers, "specs/") {
		t.Fatalf("applied spec should cover the code files the agent changed, got %q\n%s", covers, out)
	}
	if !strings.Contains(out, "Other specs cover files this run changed") || !strings.Contains(out, other.ID()+" (shared.go)") {
		t.Fatalf("should warn about other specs covering changed files:\n%s", out)
	}
}
