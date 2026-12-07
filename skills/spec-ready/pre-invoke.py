#!/usr/bin/env python3
"""Fail spec apply or accept when target specs are not ready."""

import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

BARE_TODO = re.compile(r"^TODO\b")
TODO_ITEM = re.compile(r"^(?:[-*+]|\d+\.)\s+(?:\[[ xX]\]\s+)?TODO\b")
ADDRESSES_TODO = re.compile(r"^Addresses:\s*TODO\b")


def split_frontmatter(text):
    lines = text.splitlines()
    if not lines or lines[0] != "---":
        return [], lines, 0
    for index in range(1, len(lines)):
        if lines[index] == "---":
            return lines[1:index], lines[index + 1 :], index + 1
    return [], lines, 0


def frontmatter_value_present(lines, key):
    pattern = re.compile(rf"^{re.escape(key)}\s*:\s*(.*)$")
    for index, line in enumerate(lines):
        match = pattern.match(line)
        if not match:
            continue
        value = match.group(1).strip()
        if value and value not in {"[]", "{}", "null", "~"}:
            return True
        for continuation in lines[index + 1 :]:
            if not continuation.strip():
                continue
            if continuation.startswith((" ", "\t")):
                return bool(continuation.strip())
            break
        return False
    return False


def unresolved_placeholders(body_lines, body_offset):
    findings = []
    in_fence = False
    fence_char = ""
    for index, raw in enumerate(body_lines, start=body_offset + 1):
        trimmed = raw.strip()
        if trimmed.startswith(("```", "~~~")):
            marker = trimmed[:3]
            if not in_fence:
                in_fence = True
                fence_char = marker[0]
            elif marker[0] == fence_char:
                in_fence = False
            continue
        if in_fence:
            continue
        if (
            BARE_TODO.match(trimmed)
            or TODO_ITEM.match(trimmed)
            or ADDRESSES_TODO.match(trimmed)
            or trimmed == "# {{.Title}}"
        ):
            findings.append(f"line {index}: {trimmed}")
    return findings


def section_text(body, heading):
    pattern = re.compile(
        rf"(?ms)^##\s+{re.escape(heading)}\s*$\n?(.*?)(?=^##\s+|\Z)"
    )
    match = pattern.search(body)
    return match.group(1) if match else None


def load_live_specs(root):
    specs = {}
    specs_dir = root / "specs"
    if not specs_dir.is_dir():
        return specs
    for path in specs_dir.rglob("*.md"):
        rel = path.relative_to(root)
        if "archive" in rel.parts:
            continue
        text = path.read_text(encoding="utf-8")
        match = re.search(r"(?m)^id:\s*(\S+)\s*$", text)
        if match:
            specs[match.group(1)] = (path, text)
    return specs


def spec_validate_command(root):
    local = root / "spec"
    if local.is_file() and os.access(local, os.X_OK):
        return [str(local), "validate"]
    if shutil.which("spec"):
        return ["spec", "validate"]
    return None


def main():
    root = Path(os.environ["SPEC_REPO_ROOT"])
    operation = "apply"
    target_env = os.environ.get("SPEC_APPLY_TARGETS")
    if target_env is None:
        operation = "accept"
        target_env = os.environ.get("SPEC_ACCEPT_TARGETS", "")
    targets = [target for target in target_env.split(",") if target]
    if not targets:
        print(f"spec-ready: no {operation} targets supplied")
        return 0

    errors = []
    specs = load_live_specs(root)

    for target in targets:
        hit = specs.get(target)
        if hit is None:
            errors.append(f"{target}: no live, unarchived spec found")
            continue

        path, text = hit
        rel = path.relative_to(root)
        frontmatter, body_lines, body_offset = split_frontmatter(text)
        body = "\n".join(body_lines)

        placeholders = unresolved_placeholders(body_lines, body_offset)
        for finding in placeholders:
            errors.append(f"{target}: unresolved template placeholder in {rel} ({finding})")

        type_match = re.search(r"(?m)^type:\s*(\S+)\s*$", text)
        spec_type = type_match.group(1) if type_match else ""

        if spec_type == "feature":
            acceptance = section_text(body, "Acceptance Criteria")
            if acceptance is None or not re.search(r"(?m)^\s*-\s+\[[ xX]\]", acceptance):
                errors.append(f"{target}: feature has no checkbox acceptance criteria")
            if not frontmatter_value_present(frontmatter, "covers"):
                errors.append(f"{target}: feature has no covers: declaration")

        if spec_type == "task":
            impact = section_text(body, "Spec Impact")
            if impact is None or not impact.strip():
                errors.append(f"{target}: task has no Spec Impact content")

    if not errors:
        command = spec_validate_command(root)
        if command is None:
            errors.append("spec validate unavailable: no executable at $SPEC_REPO_ROOT/spec or on PATH")
        else:
            result = subprocess.run(
                command,
                cwd=root,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                check=False,
            )
            if result.returncode != 0:
                errors.append("spec validate failed:\n" + result.stdout.strip())

    if errors:
        print("spec-ready gate failed:", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        print(f"Update the target spec, then rerun spec {operation}.", file=sys.stderr)
        return 1

    print(f"spec-ready: {len(targets)} target(s) passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
