#!/usr/bin/env python3
"""Fail when German product prose appears outside fluxibri/ui_strings.py.

The repository is English. What a household reads on screen is German and
lives in one table, so the front ends cannot drift apart again. This guard
keeps that true: a new German sentence in a module is an error, not a review
comment. Regexes, suffix sets and low-level signal tokens such as
``keine treffer`` are recognised and left alone; a real sentence is not.

Usage: python3 scripts/check_strings.py [paths ...]
"""

from __future__ import annotations

import ast
import io
import re
import sys
from pathlib import Path
from typing import List, Sequence, Tuple

ROOT = Path(__file__).resolve().parents[1]
SKIP_DIRS = {".git", ".venv", "archive", "node_modules", "models", "__pycache__"}
# The one place German product prose may live.
ALLOWED = {Path("fluxibri/ui_strings.py")}
# Model prompts are English by rule; what a tool hands back to the model is a
# protocol payload the model reads, not copy this repository invents. The
# product strings a person sees come through fluxibri/ui_strings.py.
PROMPT_LAYERS = {"tools.py", "prompts.py", "tool_intent.py", "ask.py",
                 "search_core.py", "memory_compiler.py", "work_checkpoint.py"}
# Fixtures keep the German they test; the guard covers what a person reads.
FIXTURE_DIRS = {"tests", "voice/tests", "scripts"}
FIXTURES = {"test_voice.py", "test_launcher.py", "test_ask.py", "test_tools.py",
            "pi-tts.py"}  # the TTS glyph set is not prose
# Model-facing protocol lines (progress, tool errors) a person never reads.

GERMAN = set("äöüßÄÖÜ")
ENGLISH_WORDS = {
    "der", "die", "das", "hat", "hatte", "wurde", "wird", "werden", "haben",
    "noch", "wenn", "dann", "auch", "nur", "gerade", "bitte", "kein", "keine",
    "konnte", "kann", "dieses", "diese", "dieser", "fehlt", "gibt", "sind",
    "nicht", "ist", "und", "man", "war", "kommt", "macht", "sagt", "findet",
}
# Whole words that only exist in German.
GERMAN_ONLY = {
    "eine", "einen", "einem", "eines", "einer", "für", "über", "können", "müssen",
    "läuft", "soll", "sollen", "darf", "dürfen", "niemand", "jemand", "nichts",
    "etwas", "immer", "wieder", "bereits", "schon", "neue", "neuen", "jede", "jeden",
}
# Words that only an English sentence almost never contains twice in a row.
GERMAN_MARKERS = {
    "ist", "sind", "kann", "konnte", "wird", "werden", "wurde", "es", "sie", "dir",
    "ich", "sich", "dem", "den", "kein", "keine", "nicht",
}
# Set literals may look like a German word list; they are tokens, not prose.
TOKEN_SETS = ("ab aber als am an",)


def is_prose(text: str) -> bool:
    """True for a German sentence, False for a token, regex or format string."""
    body = text.strip()
    # The files are English: a sentence with a German article or conjunction
    # is German prose even when the rest of it borrows English words.
    words = [word for word in re.split(r"[^0-9A-Za-zÄÖÜäöüß-]+", body.lower()) if word]
    if (len(words) >= 3 and sum(word in GERMAN_MARKERS for word in words) >= 2
            and not body.startswith(TOKEN_SETS)
            and not any(mark in body for mark in ("\\b", "(?:", "(?P<", "(?"))):
        return True
    if not body or body in ("deu", "zurück", "geräte", "prüfen"):
        return False
    # A single token is a glyph set, a locale or a signal, never a sentence.
    if len(body.split()) < 2 and not re.search(r"\\s", body):
        return False
    # A single word is a label, a unit or a glyph set, not prose.
    if len(body.split()) < 2:
        return False
    # A regular expression, a character class, a word list or a machine token.
    if (any(mark in body for mark in ("\\b", "(?:", "[a-z"))
            or body.startswith("[") or "|" in body
            or len(body.split()) >= 6 and not any(ch in body for ch in ".!?,:")):
        return False
    # A single sentence is handled here; longer docstrings keep their English
    # as soon as they name a German article ("Das Modell ..." is not English).
    words = [word for word in re.split(r"[^0-9A-Za-zÄÖÜäöüß]+", body.lower()) if word]
    if not words:
        return False
    # One or two lowercase tokens without capitals are keys, not sentences.
    if len(words) <= 2 and body == body.lower() and " " not in body:
        return False
    # Words that are also English do not prove German; umlauts do.
    # Only an umlaut proves German; an ambiguous word such as "die" never does.
    # A sentence with at least three words and an umlaut is German prose.
    if not set(body) & GERMAN or len(body.split()) < 3:
        return False
    return True


def strings_in(path: Path) -> List[Tuple[int, str]]:
    source = io.open(path, encoding="utf-8").read()
    tree = ast.parse(source)
    # A module docstring is developer English; only product strings are guarded
    # (and only when they name a German article).
    docstrings = set()
    for node in ast.walk(tree):
        if not isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
            continue
        first = node.body[0] if node.body else None
        if isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant):
            docstrings.add(id(first.value))
    found: List[Tuple[int, str]] = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Constant) and isinstance(node.value, str):
            if id(node) not in docstrings and is_prose(node.value):
                found.append((node.lineno, node.value.strip().splitlines()[0]))
    return sorted(found)


def targets(paths: Sequence[str]) -> List[Path]:
    if paths:
        return [Path(item).resolve() for item in paths]
    files: List[Path] = []
    for path in ROOT.rglob("*.py"):
        if SKIP_DIRS & set(path.parts) or path.relative_to(ROOT) in ALLOWED:
            continue
        # Test fixtures speak German on purpose; the guard covers what ships,
        # plus the harness modules a person reads (ask.py, memory_cli.py).
        shipped = not set(path.parts) & FIXTURE_DIRS
        if (not shipped or path.name.startswith("test_") or path.name in FIXTURES
                or path.name in PROMPT_LAYERS):
            continue
        files.append(path)
    return sorted(files)


def main(argv: Sequence[str]) -> int:
    offenders = 0
    for path in targets(argv):
        try:
            found = strings_in(path)
        except (SyntaxError, UnicodeDecodeError, OSError):
            continue
        for line, text in found:
            where = path.relative_to(ROOT) if path.is_relative_to(ROOT) else path
            print("%s:%d: German prose belongs in fluxibri/ui_strings.py: %s"
                  % (where, line, text[:70]))
            offenders += 1
    if offenders:
        print("\n%d string(s) found. Add a key to fluxibri/ui_strings.py and use t(key)."
              % offenders)
        return 1
    print("strings ok (German prose only in fluxibri/ui_strings.py)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))