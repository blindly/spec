package main

// topicDoc pairs a help topic name with its guide text. Topics are not
// commands — they explain the concepts and workflows behind subsystems
// users must configure by hand. `spec help <topic>` resolves them after
// command lookup, so a topic may never shadow a command.
type topicDoc struct {
	name  string
	block string
}

var topicDocs = []topicDoc{
	{"hooks", `spec help hooks — git hooks

spec installs and maintains three git hooks (spec sync):

  pre-commit   runs the repo's pre_commit: checks from .spec/config.yml
               via spec precheck
  commit-msg   checks that commits cover their changes with a spec
               (conventional-commit attestation rules)
  pre-push     coverage gate: a push changing files outside specs/ and
               .spec/ must include a spec update in the same push

Installation model:

  Hooks are resolved fresh by spec sync and copied into git's hooks dir
  (core.hooksPath is respected) as snapshots. They are never executed
  live from the working tree, so pulling a checkout cannot silently
  change hook behavior — sync is the explicit activation step. A
  manifest (.spec-hooks.json in the hooks dir) records what spec
  installed; foreign hooks spec does not own are left alone and reported
  as "unmanaged" by spec status / spec check.

Repo-owned hooks — .spec/hooks/<name>:

  A file in .spec/hooks/ with a valid git hook name is copied into the
  hooks dir on spec sync. A same-named file replaces spec's built-in
  hook wholesale; any other valid hook name adds a hook spec does not
  provide. To keep built-in behavior inside a replacement, delegate to
  the binary before or after your own logic:

      #!/bin/sh
      # ...repo-specific checks...
      exec spec hook pre-push      # coverage gate (pre-push)
      # or: spec hook commit-msg "$1"  (commit-msg)
      # or: exec spec precheck         (pre-commit)

  Edit the source in .spec/hooks/, then run spec sync — editing the
  installed copy instead is lost on the next sync.

Bypasses:

  SPEC_SKIP=1 git push / git commit   one-shot escape for spec-neutral
                                      bulk changes
  spec push --force                   bypasses the in-process gate once

  spec push runs the same coverage gate in-process before pushing, so
  the rule holds even where hooks cannot run.

See also: spec help sync, spec help push, spec help precheck`},

	{"skills", `spec help skills — agent skills

Skills are instruction packages agents read (a SKILL.md plus supporting
files). spec manages three layers:

  library     <global config dir>/skills/<name>/ — shared across repos,
              opt in per repo with the skills: key in .spec/config.yml
  repo        .spec/skills/<name>/ — owned by the repo, committed and
              shared with forks; always active for that repo
  installed   generated copies in each agent's skill dir (for example
              .agents/skills/ or .devin/skills/) — never edit these;
              regenerate with spec sync

Lifecycle:

  spec sync          installs or refreshes the resolved skill set and
                     reports stale or missing installs
  spec update        refreshes the managed operational library after
                     self-updates; unrelated user-local skills are
                     ignored

Managed operational skills (spec, spec-ready, and patterns) are
embedded in the binary, implicitly enabled at user level, and installed only
into user-level agent skill dirs. Use .spec/skills/<name>/ as an explicit
repo fork instead of editing their managed copies.

A repo skill is the standard way to give agents project-specific
conventions: create .spec/skills/<name>/SKILL.md, commit it, and
spec sync makes it visible to every supported agent working in the
repo. Library skills are the same idea shared across repos — create
them once in the global skills dir and opt in with skills: in each
repo's .spec/config.yml.

See also: spec help sync, spec help update`},
}

var topicDocByName = func() map[string]string {
	m := map[string]string{}
	for _, d := range topicDocs {
		m[d.name] = d.block
	}
	return m
}()

// topicNames lists topic names in registry order, for error messages,
// the usage footer, and shell completion.
func topicNames() []string {
	names := make([]string, 0, len(topicDocs))
	for _, d := range topicDocs {
		names = append(names, d.name)
	}
	return names
}
