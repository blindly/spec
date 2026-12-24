---
covers: [main.go, tui_test.go, tui_unix_test.go, internal/config/config.go, internal/config/list.go, internal/maintenance/tui.go, internal/cmddoc/help.go, internal/cmdhelp/completion.go, README.md]
created: 2026-12-23
id: FEAT-124
status: implemented
title: spec tui launches a configured dashboard command
type: feature
---

# spec tui launches a configured dashboard command

## Summary

Add a `tui:` configuration key holding a single command string and a `spec tui` command that launches it from the repository root as an interactive child process. This gives each repo one discoverable place to define and run its own dashboard CLI (a terminal UI, a status board, a monitoring script).

`spec tui` is an *interactive launcher*, not a pipeline command: it is modeled on `spec view`'s viewer exec (`internal/cmdweb/view.go`), which already wires `os.Stdin`/`os.Stdout`/`os.Stderr` to a configured command. It deliberately does not reuse the `probe`/`build`/`audit` runner, whose process-group isolation, `agent_timeout`, and output verdicts are wrong for a long-running interactive program.

Unlike `probes:`, `tui:` is a single scalar command, not a list: a repo has one dashboard. The repo value replaces the global default, and there is no merge.

## Motivation

Repos accumulate dashboard tooling — bespoke TUIs, `make dashboard` targets, scripts that aggregate service health — that contributors have to dig for. A configured key plus a matching `spec` command makes the dashboard discoverable (`spec help`, `spec config`) and runnable (`spec tui`) without spec interpreting or wrapping the dashboard's output.

`spec web` is a different surface: it renders spec repository state in a browser. `spec tui` does not fall back to it; with no configured command it fails with guidance.

## Requirements

This feature does not claim an existing project REQ. It adds an explicit launcher command; it must not change the behavior of `spec web`, `spec status`, `spec probe`, `spec build`, `spec view`, or `spec verify`.

## Design

- Add `tui:` as a scalar command string, `global+repo` scope. A repo value replaces the global value wholesale; there is no list form. A non-scalar value (e.g. `tui: [a, b]`) or empty string is a configuration error reported by `spec config`/`spec tui`; `tui: ""` does not inherit a global command. Document it alongside `probes:` in config docs and `spec config` output.
- Add `spec tui` (no arguments; passing arguments is a usage error — argument passthrough to the dashboard is out of scope) that executes the configured command from the repository root.
- Launch semantics follow the viewer precedent, not the pipeline runner:
  - Parse the command with the same `git.SplitArgs` argv parsing as `probes:`/`audit:` (quotes group arguments; no implicit shell; reject empty argv and NUL bytes before launch).
  - Wire `cmd.Stdin = os.Stdin`, `cmd.Stdout = os.Stdout`, `cmd.Stderr = os.Stderr` so the child shares the terminal and spec's process group. Do not call `proc.Isolate` or set `Setpgid`: the child stays in the foreground process group, so terminal input works (no SIGTTIN) and Ctrl-C delivers SIGINT to both spec and the dashboard natively.
  - Do not apply `agent_timeout` or any deadline context — an interactive dashboard runs until the user exits it. There is no timeout to configure.
  - Do not install custom signal forwarding or kill the child on spec interruption: spec suppresses its own default SIGINT exit while waiting; the child receives SIGINT directly and can restore terminal state. spec must not SIGKILL the process group.
- Exit status: `spec tui` exits with the dashboard's own exit code (e.g. `130` on SIGINT, the child's code otherwise). This requires the dispatch path used by `runTui` to return an exit code rather than collapsing every failure to `1`; failing to start the process or a malformed/missing `tui:` still exits nonzero with a diagnostic on stderr.
- With no configured `tui:`, exit nonzero with a message explaining how to configure it. Do not fall back to `spec web` or any other surface.
- Provide command help, shell completion entries, and README/config documentation describing the key, its single-command semantics, its interactive launch behavior, and the no-fallback failure behavior.

## Acceptance Criteria

- [x] `spec tui` runs the configured command from the repository root with stdin/stdout/stderr connected to spec's own streams, and the child shares spec's process group (no `Setpgid`, no process-group kill).
- [x] Command strings use audit-compatible argument parsing, including quoted arguments, without implicit shell expansion; empty argv and NUL bytes are rejected before launch.
- [x] `spec tui` applies no timeout: a child running longer than `agent_timeout` is unaffected.
- [x] Interrupting `spec tui` (Ctrl-C) delivers SIGINT to the child directly; spec waits for the child and exits with the child's exit code, including `130`-style signal exits.
- [x] A repo `tui:` value replaces the global value; the effective value is a single scalar command — list or empty values are configuration errors.
- [x] With no configured `tui:`, `spec tui` exits nonzero and prints configuration guidance; it does not invoke `spec web`.
- [x] A malformed command or process start failure exits nonzero with an actionable diagnostic on stderr.
- [x] Help, completion, and config documentation describe the key and its semantics.
- [x] Tests cover successful launch with streamed stdio, quoting, repo-over-global precedence, missing/empty/list configuration, malformed configuration, start failure, and child exit-code propagation. Existing probe, view, web, and verify behavior remains unchanged.
