package repo

import (
	"regexp"

	"github.com/blindly/spec/internal/spec"
)

const (
	IdeaRefined   = "refined"
	IdeaDiscarded = "discarded"
	IdeaTodo      = "TODO: what's the idea?"
)

// SetSpecMeta rewrites a spec's frontmatter keys (nil value deletes).
func SetSpecMeta(s *spec.Spec, kv map[string][]string) error {
	meta := map[string][]string{}
	for k, v := range s.Meta {
		meta[k] = v
	}
	for k, v := range kv {
		if v == nil {
			delete(meta, k)
		} else {
			meta[k] = v
		}
	}
	if err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(meta, s.Body)), 0o644); err != nil {
		return err
	}
	s.Meta = meta
	return nil
}

var (
	AdrSignals     = []string{"instead of", "chose", "choose", "alternative", " vs ", " vs.", "versus", "should we", "trade-off", "tradeoff", "decide", "decision"}
	TaskSignal     = regexp.MustCompile(`\b(bugs?|fix(?:es|ing)?|regressions?|investigat(?:e|ion)|refactor(?:ing)?|migrat(?:e|ion)|upgrades?|chores?|cleanups?|clean up)\b`)
	FeatureSignals = []string{"- [ ]", "- [x]", " should ", " must ", "users can", "add support", "allow "}
)
