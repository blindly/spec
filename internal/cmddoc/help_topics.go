package cmddoc

// topicDoc pairs a help topic name with its guide text. Topics are not
// commands — they explain the concepts and workflows behind subsystems
// users must configure by hand. `spec help <topic>` resolves them after
// command lookup, so a topic may never shadow a command.
type topicDoc struct {
	Name  string
	block string
}

var TopicDocs = []topicDoc{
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

Managed operational skills (spec, spec-ready, patterns, and red-team) are
embedded in the binary, implicitly enabled at user level, and installed only
into user-level agent skill dirs. Use .spec/skills/<name>/ as an explicit
repo fork instead of editing their managed copies. spec-ready and red-team
provide opt-in pre-accept gates; see spec help accept for configuration.

A repo skill is the standard way to give agents project-specific
conventions: create .spec/skills/<name>/SKILL.md, commit it, and
spec sync makes it visible to every supported agent working in the
repo. Library skills are the same idea shared across repos — create
them once in the global skills dir and opt in with skills: in each
repo's .spec/config.yml.

See also: spec help sync, spec help update`},

	{"writing", `spec help writing — writing a useful spec

Structure is the floor, not the ceiling. spec validate and the spec-ready
gate prove the headings and frontmatter are present; they cannot tell a
reviewer whether the spec is worth building. These habits make a spec
useful to a reviewer, an implementer, and an agent.

Separate the four questions

  Problem    What is wrong or missing, and for whom? (Problem/Motivation)
  Requirements  What must be true when this is done? (Requirements)
  Design     How did you choose to satisfy them? (Design)
  Acceptance  How will we observe that it works? (Acceptance Criteria)

Keep them separate. A requirement that names a library is usually design; a
design step that restates the goal adds nothing; an acceptance criterion that
explains motivation is harder to check.

Write verifiable acceptance criteria

  vague     "retry works correctly"
  specific  "a failed job is retried up to three times, then marked dead;
            its attempt count survives a restart"

A criterion should be something a person or a test can confirm or refute.
"Works", "is fast", and "handles edge cases" are placeholders — replace them
with the observable behavior and its limits.

Choose the right scope

  - New behavior with a distinct outcome          → a feature spec
  - Behavior another living spec already describes → update that spec
  - A fix, refactor, migration, or chore          → a task with Spec Impact

When a task changes behavior, update the project or feature spec it touches
in the same change, so living specs stay accurate (a spec that no longer
matches the code is worse than none). Split features when each phase ships
distinct behavior; keep one feature when the phases are only internal order.

Link requirements and files — they are different

  Addresses: REQ-014        feature → project requirement (traceability)
  covers: [parser.go]       spec → implementation files (drift detection)

Addresses: builds the REQ coverage that spec trace/status report. covers:
drives drift: when a covered file changes, spec drift flags the spec until
it is updated or reverified. Both should be honest; neither is decoration.

The lifecycle is a path, not a gate

  draft → proposed → accepted → implemented

Human judgment belongs throughout. Write and refine in draft; move to
proposed when ready for review; a person accepts (spec accept), which lets
bare spec apply run; the agent implements; you review the result and the
acceptance criteria before trusting it. An agent should not approve its own
output — acceptance is a human decision.

See also: spec help new, spec validate, spec check (semantic lint),
spec drift (coverage freshness)`},
}

var TopicDocByName = func() map[string]string {
	m := map[string]string{}
	for _, d := range TopicDocs {
		m[d.Name] = d.block
	}
	return m
}()

// TopicNames lists topic names in registry order, for error messages,
// the usage footer, and shell completion.
func TopicNames() []string {
	names := make([]string, 0, len(TopicDocs))
	for _, d := range TopicDocs {
		names = append(names, d.Name)
	}
	return names
}
