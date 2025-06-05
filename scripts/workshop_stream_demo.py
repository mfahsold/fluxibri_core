#!/usr/bin/env python
"""Simulate a naming workshop using streaming workers.

Four personas comment on a randomly chosen project name. Instead of
printing the full reply in one go, this script streams tokens from the
``worker_small.generate_stream`` helper and prints them as they arrive.
This mimics how the orchestrator would forward gRPC streaming responses
from multiple agents.
"""

from __future__ import annotations

import asyncio
import random
import re
from pathlib import Path

from llm_local.llm_service.worker_small import generate_stream

# Persona descriptions used for prompts
PERSONAS = [
    ("Alex", "Tech Lead", "achtet auf klare Technik"),
    ("Nina", "Marketing", "möchte einen eingängigen Namen"),
    ("Sam", "Ops", "denkt an stabile Abläufe"),
    ("Mira", "Design", "achtet auf Nutzeransprache"),
]


def load_candidate_names() -> list[str]:
    """Return list of potential names from ``MarketingIdeas.md``."""
    pattern = re.compile(r"^\d+\. \*\*(.+?)\*\*")
    lines = Path("MarketingIdeas.md").read_text(encoding="utf-8").splitlines()
    return [m.group(1) for line in lines if (m := pattern.match(line.strip()))]


def load_tagline() -> str:
    """Extract the core motto from ``README.md``."""
    for line in Path("README.md").read_text(encoding="utf-8").splitlines():
        if "Cloudless by default" in line:
            return line.strip()
    return "Cloudless by default – Sustainable by design"


async def persona_worker(
    persona: tuple[str, str, str],
    chosen_name: str,
    tagline: str,
    stream: asyncio.Queue[tuple[str, str]],
) -> None:
    """Generate tokens for one persona and push them onto ``stream``."""
    who, role, note = persona
    prompt = (
        f"{who} ({role}) {note}. Was hältst du von '{chosen_name}' als Projektnamen? "
        f"Beziehe dich auf das Motto '{tagline}'."
    )
    for tok in generate_stream(prompt, max_tokens=60):
        await stream.put((who, tok))
    await stream.put((who, "\n"))


async def orchestrate_round(chosen_name: str, tagline: str) -> None:
    """Start all persona workers and print their token streams interleaved."""
    queue: asyncio.Queue[tuple[str, str]] = asyncio.Queue()
    tasks = [
        asyncio.create_task(persona_worker(p, chosen_name, tagline, queue))
        for p in PERSONAS
    ]
    remaining = len(tasks)
    while remaining:
        who, tok = await queue.get()
        print(f"{who}: {tok}", end="", flush=True)
        if tok == "\n":
            remaining -= 1
    await asyncio.gather(*tasks)


async def main() -> None:
    names = load_candidate_names()
    tagline = load_tagline()
    print("=== Naming Workshop Stream (Demo) ===")
    chosen_name = random.choice(names)
    print(f"Vorgeschlagener Name: {chosen_name}\n")
    await orchestrate_round(chosen_name, tagline)
    print("\nWorkshop beendet.")


if __name__ == "__main__":
    asyncio.run(main())
