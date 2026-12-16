"""Bounded, model-independent context from completed local dialogue."""

import json

from fluxibri.search_core import bm25_scores
from harness.memory_base import CHARS_PER_TOKEN

HEADER = "[Bisheriges Gespräch]\n"


def pack(lines, byte_budget, *, render=str):
    """Keep fitting whole entries in priority order, skipping oversized ones."""
    selected = []
    for line in lines:
        cost = len(render(line).encode("utf-8"))
        if cost <= byte_budget:
            selected.append(line)
            byte_budget -= cost
    return selected


def conversation_block(turns, budget_tokens, *, query=""):
    turns = tuple(turns)
    lines = [json.dumps({"user": turn["user"], "assistant": turn["assistant"]},
                        ensure_ascii=False, separators=(",", ":")) + "\n" for turn in turns]
    newest = len(lines) - 1
    order = range(newest, -1, -1)
    if query and newest > 0:
        hits = bm25_scores(query, [turn["user"] + "\n" + turn["assistant"] for turn in turns])
        # Keep the latest exchange first for pronouns and continuations. Spend
        # the remaining room on relevant prior turns, with recency for ties.
        order = [newest, *sorted(range(newest), key=lambda index: (hits[index], index), reverse=True)]
    selected = pack(order, budget_tokens * CHARS_PER_TOKEN - len(HEADER.encode("utf-8")),
                    render=lines.__getitem__)
    return HEADER + "".join(lines[index] for index in sorted(selected)) if selected else ""
