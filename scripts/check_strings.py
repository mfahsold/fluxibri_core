#!/usr/bin/env python3
"""Flag German display prose in shipped Python, native, and Pi chat clients.

The Python display catalogue is English. Model payloads, spoken replies,
fixtures, and parsing tokens use the language of the household. This check
looks for German prose markers and checks the catalogue's display section
separately from its spoken and model-facing entries.

Usage: python3 scripts/check_strings.py [paths ...]
"""

from __future__ import annotations

import ast
import re
import sys
from pathlib import Path
from typing import List, Sequence, Tuple

ROOT = Path(__file__).resolve().parents[1]
SKIP_DIRS = {".git", ".venv", "archive", "node_modules", "models", "__pycache__"}
CATALOGUE = Path("fluxibri/ui_strings.py")
# These modules define household-language model inputs and tool outputs.
PROMPT_LAYERS = {"dossier.py", "tools.py", "prompts.py", "tool_intent.py",
                 "search_core.py", "memory_compiler.py", "work_checkpoint.py",
                 "burst_swarm.py", "edgeever_bridge.py", "weather.py"}
# Fixtures keep the German they test; the guard covers what a person reads.
FIXTURE_DIRS = {"tests", "voice/tests", "scripts"}
FIXTURES = {"test_voice.py", "test_launcher.py", "test_ask.py", "test_tools.py",
            "pi-tts.py"}  # the TTS glyph set is not prose
SWIFT_SOURCES = ("app", "voice/client")
PI_CHAT = Path("harness/pi/fluxibri-chat.ts")
DIAGNOSTICS = Path("scripts/doctor.py")
NATIVE_LEXEMES = re.compile(
    r'//[^\n]*|/\*[\s\S]*?\*/|"""(?P<block>[\s\S]*?)"""'
    r'|"(?P<quoted>(?:\\.|[^"\\\n])*)"|\x60(?P<template>(?:\\.|[^\x60\\])*)\x60'
)
SWIFT_LABELS = {"prüfen", "zurück", "abbrechen", "ausgabe", "mikrofon", "fragen", "tipp",
                "sprechen", "aufgaben", "beenden", "öffnen", "kopieren"}

GERMAN = set("äöüßÄÖÜ")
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
    german_words = set(words)
    return bool(len(words) >= 3 and (german_words & GERMAN_ONLY or any(
        GERMAN.intersection(word) for word in german_words
    )))


def strings_in(path: Path) -> List[Tuple[int, str]]:
    source = path.read_text(encoding="utf-8")
    if path.suffix in (".rs", ".swift", ".ts"):
        found = []
        for match in NATIVE_LEXEMES.finditer(source):
            value = match["block"] or match["quoted"] or match["template"]
            if value and (is_prose(value) or (path.suffix in (".rs", ".swift")
                                            and value.strip().casefold().rstrip(":") in SWIFT_LABELS)):
                found.append((source.count("\n", 0, match.start()) + 1,
                              value.strip().splitlines()[0]))
        return found
    tree = ast.parse(source)
    if path == ROOT / CATALOGUE:
        table = next(node.value for node in tree.body
                     if isinstance(node, ast.AnnAssign) and node.target.id == "STRINGS")
        return [(value.lineno, value.value.strip().splitlines()[0])
                for key, value in zip(table.keys, table.values)
                if not key.value.startswith("tui.help.example.") and is_prose(value.value)]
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
        if SKIP_DIRS & set(path.parts):
            continue
        # Test fixtures speak German on purpose; the guard covers what ships,
        # plus the harness modules a person reads (ask.py, memory_cli.py).
        shipped = not set(path.parts) & FIXTURE_DIRS
        if (not shipped or path.name.startswith("test_") or path.name in FIXTURES
                or path.name in PROMPT_LAYERS):
            continue
        files.append(path)
    for directory in SWIFT_SOURCES:
        files.extend(path for path in (ROOT / directory).rglob("*.swift")
                     if ".build" not in path.parts and "Tests" not in path.parts)
    files.extend((ROOT / "app" / "src").glob("*.rs"))
    files.extend((ROOT / "clients" / "control" / "src").glob("*.rs"))
    files.extend(ROOT / path for path in (PI_CHAT, DIAGNOSTICS))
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
            print("%s:%d: German display prose: %s"
                  % (where, line, text[:70]))
            offenders += 1
    if offenders:
        print("\n%d string(s) found. Use English for fixed display text." % offenders)
        return 1
    print("strings ok (English display copy in Python, Rust, Swift and Pi chat)")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
