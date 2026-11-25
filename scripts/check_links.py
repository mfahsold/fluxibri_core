#!/usr/bin/env python3
"""Fail on relative markdown links that point at files which do not exist."""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SKIP = {".git", ".venv", "__pycache__", "models", "node_modules"}
LINK = re.compile(r"\]\(([^)#\s]+)(?:#[^)]*)?\)")


def markdown_files():
    for path in ROOT.rglob("*.md"):
        if SKIP & set(path.relative_to(ROOT).parts):
            continue
        yield path


def main():
    broken = []
    for path in markdown_files():
        for target in LINK.findall(path.read_text(encoding="utf-8")):
            if "://" in target or target.startswith("mailto:"):
                continue
            if not (path.parent / target).exists():
                broken.append("%s -> %s" % (path.relative_to(ROOT), target))
    if broken:
        print("broken links:")
        for line in broken:
            print("  " + line)
        return 1
    print("links ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
