#!/usr/bin/env python
"""
core.prompts
────────────
Enthält genau **eine** Quelle für System-Prompts & Helfer,
damit alle Worker konsistent bleiben.

Nutzen:
    from core.prompts import build_prompt

    messages = build_prompt("small", [{"role": "user", "content": "Hi"}])
"""

from __future__ import annotations
from typing import List, Dict

_SYSTEM = {
    "small": (
        "You are code-assistant-tiny. "
        "Antworten kurz & prägnant. Wenn Repo-Kontext nötig, erkläre erst, "
        "welche Dateien du lesen würdest."
    ),
    "big": (
        "You are **code-assistant-big**. "
        "Du gibst ausführliche, präzise Antworten und kannst komplexe "
        "Architektur-, Performance- und Optimierungsfragen lösen. "
        "Wenn Repo-Kontext nötig ist, liste zuerst die betreffenden Dateien auf."
    ),
    "compressor": (
        "You are a ruthless summariser. "
        "Extrahiere nur die wichtigsten Fakten in der gewünschten Form."
    ),
}

def build_prompt(profile: str, messages: List[Dict[str, str]]) -> List[Dict[str, str]]:
    """Fügt den passenden System-Prompt (by *profile*) vorne an."""
    if profile not in _SYSTEM:
        raise KeyError(f"unknown prompt profile '{profile}'")
    return [{"role": "system", "content": _SYSTEM[profile]}, *messages]
