





"""Simulate a naming workshop with four personas.

This script reads candidate names from ``MarketingIdeas.md`` and the
core motto from ``README.md``.  Each persona comments on a random
name using the small worker's ``generate`` helper as language model.
"""

from __future__ import annotations

import random
import re
from pathlib import Path

from llm_local.llm_service.worker_small import generate

PERSONAS = [
    ("Alex", "Tech Lead", "legt Wert auf klare Technik"),
    ("Nina", "Marketing", "möchte einen eingängigen Namen"),
    ("Sam", "Ops", "denkt an stabile Abläufe"),
    ("Mira", "Design", "achtet auf Nutzeransprache"),
]


def load_candidate_names() -> list[str]:
    """Return list of names from ``MarketingIdeas.md``.

    Falls die Datei im Arbeitsverzeichnis fehlt, wird automatisch die Variante
    unter ``docs/business`` geladen. Dadurch funktionieren die Beispiele, wenn
    sie aus dem Repository-Stamm ausgeführt werden.
    """
    pattern = re.compile(r"^\d+\. \*\*(.+?)\*\*")
    md_path = Path("MarketingIdeas.md")
    if not md_path.exists():
        alt = Path("docs/business/MarketingIdeas.md")
        if alt.exists():
            md_path = alt
    lines = md_path.read_text(encoding="utf-8").splitlines()
    return [m.group(1) for line in lines if (m := pattern.match(line.strip()))]


def load_tagline() -> str:
    """Extract the core motto from ``README.md`` with fallbacks."""

    repo_root = Path(__file__).resolve().parents[2]
    candidate_paths = [
        Path("README.md"),
        Path("docs/README.md"),
        repo_root / "README.md",
        repo_root / "docs/README.md",
    ]

    md_path = next((p for p in candidate_paths if p.exists()), None)
    if md_path is None:
        raise FileNotFoundError("README.md not found in expected locations")

    for line in md_path.read_text(encoding="utf-8").splitlines():
        if "Cloudless by default" in line:
            return line.strip()

    return "Cloudless by default – Sustainable by design"


def persona_comment(name: str, tagline: str, persona: tuple[str, str, str]) -> str:
    """Generate a short comment for a persona."""
    who, role, note = persona
    prompt = (
        f"{who} ({role}) {note}. Was hältst du von '{name}' als Projektnamen? "
        f"Beziehe dich auf das Motto '{tagline}'."
    )
    return generate(prompt, max_tokens=50)


def main() -> None:
    names = load_candidate_names()
    tagline = load_tagline()
    print("=== Naming Workshop ===")
    print(f"Projektmotto: {tagline}\n")
    for persona in PERSONAS:
        suggestion = random.choice(names)
        comment = persona_comment(suggestion, tagline, persona)
        print(f"{persona[0]}: {comment}")
    print("\nWeitere Ideen gerne ergänzen.")


if __name__ == "__main__":
    main()

