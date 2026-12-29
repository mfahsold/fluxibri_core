#!/usr/bin/env python3
"""Fail on relative markdown links that point at missing files or headings.

A link like `models.md#derive-the-text-pack` is only correct while that heading
exists. The fragment was ignored for a year of edits, so it rotted silently;
this checks both halves against GitHub's anchor rules.
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SKIP = {".git", ".pytest_cache", ".venv", ".worktrees", "__pycache__", "models", "node_modules"}
LINK = re.compile(r"\]\(([^)\s]+)\)")
HEADING = re.compile(r"^#{1,6}\s+(.*?)\s*#*$", re.MULTILINE)
CODE_SPAN = re.compile(r"`[^`]*`")


def markdown_files():
    for path in ROOT.rglob("*.md"):
        if path.name.startswith("._") or SKIP & set(path.relative_to(ROOT).parts):
            continue
        yield path


def slug(text):
    """GitHub's heading anchor: lowercase, no punctuation, spaces to hyphens."""
    text = CODE_SPAN.sub("", text).strip().lower()
    text = re.sub(r"[^\w\s-]", "", text)
    return re.sub(r"\s+", "-", text)


def anchors(path):
    try:
        body = path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError):
        return set()
    return {slug(match) for match in HEADING.findall(body)}


def main():
    broken = []
    seen = {}
    for path in markdown_files():
        for raw in LINK.findall(path.read_text(encoding="utf-8")):
            if "://" in raw or raw.startswith("mailto:"):
                continue
            target, _, fragment = raw.partition("#")
            resolved = path.resolve() if not target else (path.parent / target).resolve()
            if not resolved.exists():
                broken.append("%s -> %s (file missing)" % (path.relative_to(ROOT), raw))
                continue
            if not fragment or resolved.suffix.lower() != ".md":
                continue
            if resolved not in seen:
                seen[resolved] = anchors(resolved)
            if fragment not in seen[resolved]:
                broken.append("%s -> %s (no heading #%s)" % (
                    path.relative_to(ROOT), raw, fragment))
    if broken:
        print("broken links:")
        for line in broken:
            print("  " + line)
        return 1
    print("links ok (%d files)" % sum(1 for _ in markdown_files()))
    return 0


if __name__ == "__main__":
    sys.exit(main())
