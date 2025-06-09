#!/usr/bin/env python
import random
import re
from pathlib import Path

from fluxibri.common.tagline import load_tagline

from fluxibri.llm_service.worker_small import generate_stream
import asyncio

# Persona descriptions used for prompts
PERSONAS = [
    ("Alex", "Tech Lead", "focuses on clean engineering"),
    ("Nina", "Marketing", "wants a catchy name"),
    ("Sam", "Ops", "cares about stable workflows"),
    ("Mira", "Design", "looks at user appeal"),
]


def load_candidate_names() -> list[str]:
    """Return list of potential names from ``Marketing_Namensideen.md``.

    If the file is not found in the current directory the version under
    ``docs/business`` is used so the demos work from the repo root.
    """
    pattern = re.compile(r"^\d+\. \*\*(.+?)\*\*")
    md_path = Path("Marketing_Namensideen.md")
    if not md_path.exists():
        alt = Path("docs/business/Marketing_Namensideen.md")
        if alt.exists():
            md_path = alt
    lines = md_path.read_text(encoding="utf-8").splitlines()
    return [m.group(1) for line in lines if (m := pattern.match(line.strip()))]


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
    print(f"Suggested name: {chosen_name}\n")
    await orchestrate_round(chosen_name, tagline)
    print("\nWorkshop finished.")


if __name__ == "__main__":
    asyncio.run(main())
