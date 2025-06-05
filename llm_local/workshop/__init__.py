"""Experimental naming workshop helpers.

This package bundles small helper functions that simulate how multiple
Phi-3 workers could collaborate on creative tasks. The current version
is a simple stub without real orchestration.
"""

from __future__ import annotations

import random
import re
from pathlib import Path
from typing import Iterable, Tuple

from llm_local.llm_service.worker_small import generate, generate_stream


from llm_local.alpha_evolve import AlphaEvolveLearner

# Basic persona descriptions
PERSONAS: list[tuple[str, str, str]] = [
    ("Alex", "Tech Lead", "achtet auf klare Technik"),
    ("Nina", "Marketing", "möchte einen eingängigen Namen"),
    ("Sam", "Ops", "denkt an stabile Abläufe"),
    ("Mira", "Design", "achtet auf Nutzeransprache"),
]


def load_candidate_names() -> list[str]:
    """Return project name ideas from ``MarketingIdeas.md``.

    The workshop expects the markdown file in the current working directory. If
    it is missing, a fallback in ``docs/business`` is used so that the demo works
    when executed from the repository root.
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
    """Extract the core motto from the README."""
    for line in Path("README.md").read_text(encoding="utf-8").splitlines():
        if "Cloudless by default" in line:
            return line.strip()
    return "Cloudless by default – Sustainable by design"


def persona_comment(name: str, tagline: str, persona: Tuple[str, str, str]) -> str:
    """Generate a short comment for one persona via ``worker_small``."""
    who, role, note = persona
    prompt = (
        f"{who} ({role}) {note}. Was hältst du von '{name}' als Projektnamen? "
        f"Beziehe dich auf das Motto '{tagline}'."
    )
    return generate(prompt, max_tokens=50)



def run_simple_workshop(
    personas: Iterable[Tuple[str, str, str]] = PERSONAS,
    learner: AlphaEvolveLearner | None = None,
) -> None:
    """Run a blocking workshop round without streaming.

    If ``learner`` is provided, every comment is logged via
    :class:`~llm_local.alpha_evolve.AlphaEvolveLearner` for later analysis.

    The function now collects a minimal score for each candidate based on the
    comment length so that a rough ranking can be displayed at the end.  This
    simplistic approach serves as a placeholder for future game-theoretic logic.
    """

    names = load_candidate_names()
    tagline = load_tagline()
    scores: dict[str, int] = {}
    print("=== Naming Workshop ===")
    print(f"Projektmotto: {tagline}\n")
    for persona in personas:
        suggestion = random.choice(names)
        comment = persona_comment(suggestion, tagline, persona)
        print(f"{persona[0]}: {comment}")

        scores[suggestion] = scores.get(suggestion, 0) + len(comment.split())
        if learner:
            learner.record_feedback(suggestion, comment.split())

    if scores:
        print("\nRangliste:")
        for name, points in sorted(scores.items(), key=lambda kv: kv[1], reverse=True):
            print(f"- {name}: {points} Punkte")

    print("\nWeitere Ideen gerne ergänzen.")


async def run_stream_workshop(
    personas: Iterable[Tuple[str, str, str]] = PERSONAS,
    learner: AlphaEvolveLearner | None = None,
) -> None:
    """Async variant that streams token-wise replies for each persona.

    With ``learner`` provided, token streams are logged as feedback for
    :class:`~llm_local.alpha_evolve.AlphaEvolveLearner`.
    """

    names = load_candidate_names()
    tagline = load_tagline()
    scores: dict[str, int] = {}
    print("=== Naming Workshop Stream (Demo) ===")
    for who, role, note in personas:
        chosen = random.choice(names)
        prompt = (
            f"{who} ({role}) {note}. Was hältst du von '{chosen}' als Projektnamen? "
            f"Beziehe dich auf das Motto '{tagline}'."
        )

        tokens: list[str] = []
        for tok in generate_stream(prompt, max_tokens=60):
            tokens.append(tok)
            print(f"{who}: {tok}", end="", flush=True)
        print()
        scores[chosen] = scores.get(chosen, 0) + len(tokens)
        if learner:
            learner.record_feedback(chosen, tokens)

    if scores:
        print("\nRangliste:")
        for name, points in sorted(scores.items(), key=lambda kv: kv[1], reverse=True):
            print(f"- {name}: {points} Punkte")

    print("\nWorkshop beendet.")
