#!/usr/bin/env python3
"""Delegate the pre-accept review to spec's configured agent runner."""

import os
import shutil
import subprocess
import sys


def main():
    # The managed launcher supplies its own executable, so an older spec on
    # PATH cannot accidentally handle the hook. PATH supports direct use.
    spec = os.environ.get("_SPEC_RED_TEAM_EXE") or shutil.which("spec")
    if not spec:
        sys.exit("red-team: no compatible spec executable found on PATH")
    command = [spec, "hook", "red-team"]
    try:
        if os.name == "nt":
            sys.exit(subprocess.call(command))
        os.execv(spec, command)
    except OSError as error:
        sys.exit(f"red-team: cannot start spec review helper: {error}")


if __name__ == "__main__":
    main()
