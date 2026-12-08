#!/usr/bin/env python3
"""Fail when a tracked unit binds a port the architecture table does not name.

`docs/architecture.md` owns the port convention (port -> host -> role). Units
and launch scripts are what actually bind, so every literal ``--port N`` found
under ``deploy/`` must appear in that table: a new service on a new port fails
here until the table is updated in the same change.
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TABLE = ROOT / "docs" / "architecture.md"
SCAN_DIRS = ("deploy",)
PORT_FLAG = re.compile(r"--port[= ]+(\d{2,5})\b")
TABLE_ROW = re.compile(r"^\|\s*`(\d{2,5})`\s*\|", re.MULTILINE)


def documented_ports(text):
    return {int(match) for match in TABLE_ROW.findall(text)}


def bound_ports(root):
    """Port -> files that bind it, from literal --port flags under SCAN_DIRS."""
    found = {}
    for base in SCAN_DIRS:
        for path in (root / base).rglob("*"):
            if not path.is_file() or ".venv" in path.parts:
                continue
            try:
                text = path.read_text(encoding="utf-8")
            except (OSError, UnicodeDecodeError):
                continue
            for port in PORT_FLAG.findall(text):
                found.setdefault(int(port), set()).add(str(path.relative_to(root)))
    return found


def check(documented, bound):
    return ["%s binds :%d but docs/architecture.md does not list it"
            % (", ".join(sorted(paths)), port)
            for port, paths in sorted(bound.items())
            if port not in documented]


def main():
    documented = documented_ports(TABLE.read_text(encoding="utf-8"))
    bound = bound_ports(ROOT)
    problems = check(documented, bound)
    if problems:
        print("port convention drift:")
        for line in problems:
            print("  " + line)
        return 1
    print("ports ok (%d documented, %d bound by units)"
          % (len(documented), len(bound)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
