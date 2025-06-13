"""Experimental naming workshop helpers.

This package bundles small helper functions that simulate how multiple
Phi-3 workers could collaborate on creative tasks. The current version
is a simple stub without real orchestration.
"""

from __future__ import annotations

import random
import re
from pathlib import Path
from typing import Iterable, Tuple, Sequence

from fluxibri.common.tagline import load_tagline

from fluxibri.llm_service.worker_small import generate, generate_stream


from fluxibri.alpha_evolve import AlphaEvolveLearner
from .gameplay import WorkshopGame

# Basic persona descriptions
PERSONAS: list[tuple[str, str, str]] = [
    ("Alex", "Tech Lead", "focuses on clean technology"),
    ("Nina", "Marketing", "wants a catchy name"),
    ("Sam", "Ops", "thinks about stable operations"),
    ("Mira", "Design", "cares about user appeal"),
]


def load_candidate_names() -> list[str]:
    """Return project name ideas from ``Marketing_Namensideen.md``.

    The workshop first looks for the markdown file in the current working
    directory.  If missing, ``private_docs/business/Marketing_Namensideen.md`` is tried both
    relative to the working directory and relative to the repository root so the
    demo works regardless of the launch location.
    """

    pattern = re.compile(r"^\d+\. \*\*(.+?)\*\*")
    candidate_paths = [
        Path("Marketing_Namensideen.md"),
        Path("private_docs/business/Marketing_Namensideen.md"),
        Path(__file__).resolve().parents[2] / "private_docs/business/Marketing_Namensideen.md",
    ]
    md_path = None
    for path in candidate_paths:
        if path.exists():
            md_path = path
            break
    if md_path is None:
        raise FileNotFoundError("Marketing_Namensideen.md not found in expected locations")

    lines = md_path.read_text(encoding="utf-8").splitlines()
    return [m.group(1) for line in lines if (m := pattern.match(line.strip()))]


def persona_comment(name: str, tagline: str, persona: Tuple[str, str, str]) -> str:
    """Generate a short comment for one persona via ``worker_small``."""
    who, role, note = persona
    prompt = (
        f"{who} ({role}) {note}. What do you think of '{name}' as a project name? "
        f"Refer to the tagline '{tagline}'."
    )
    return generate(prompt, max_tokens=50)


def run_simple_workshop(
    personas: Iterable[Tuple[str, str, str]] = PERSONAS,
    learner: AlphaEvolveLearner | None = None,
    game: WorkshopGame | None = None,
    candidates: Sequence[str] | None = None,
) -> None:
    """Run a blocking workshop round without streaming.

    Parameters allow injecting a :class:`WorkshopGame` instance and a custom
    candidate list so that the workshop can cover tasks beyond simple
    naming. Feedback can be logged via
    :class:`~fluxibri.alpha_evolve.AlphaEvolveLearner`.
    """

    names = list(candidates) if candidates else load_candidate_names()
    tagline = load_tagline()
    game = game or WorkshopGame()
    print("=== Naming Workshop ===")
    print(f"Projektmotto: {tagline}\n")
    for persona in personas:
        suggestion = random.choice(names)
        comment = persona_comment(suggestion, tagline, persona)
        print(f"{persona[0]}: {comment}")

        tokens = comment.split()
        game.record_comment(persona[0], suggestion, tokens)
        if learner:
            learner.record_feedback(suggestion, tokens)
            score = learner.rate_candidate(suggestion)
            print(f"  → score {score:.2f}")

    if game.candidate_scores:
        print("\nRanking:")
        for name, points in game.ranked_candidates():
            print(f"- {name}: {points} points")

    print("\nFeel free to add more ideas.")


async def run_stream_workshop(
    personas: Iterable[Tuple[str, str, str]] = PERSONAS,
    learner: AlphaEvolveLearner | None = None,
    game: WorkshopGame | None = None,
    candidates: Sequence[str] | None = None,
) -> None:
    """Async variant that streams token-wise replies for each persona.

    The ``game`` parameter tracks a minimal score based on the emitted tokens
    and can be reused across rounds. Token streams are logged via
    :class:`~fluxibri.alpha_evolve.AlphaEvolveLearner` when supplied.
    """

    names = list(candidates) if candidates else load_candidate_names()
    tagline = load_tagline()
    game = game or WorkshopGame()
    print("=== Naming Workshop Stream (Demo) ===")
    for who, role, note in personas:
        chosen = random.choice(names)
        prompt = (
            f"{who} ({role}) {note}. What do you think of '{chosen}' as a project name? "
            f"Refer to the tagline '{tagline}'."
        )

        tokens: list[str] = []
        for tok in generate_stream(prompt, max_tokens=60):
            tokens.append(tok)
            print(f"{who}: {tok}", end="", flush=True)
        print()
        game.record_comment(who, chosen, tokens)
        if learner:
            learner.record_feedback(chosen, tokens)
            score = learner.rate_candidate(chosen)
            print(f"  → score {score:.2f}")

    if game.candidate_scores:
        print("\nRanking:")
        for name, points in game.ranked_candidates():
            print(f"- {name}: {points} points")

    print("\nWorkshop finished.")
