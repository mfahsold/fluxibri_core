"""Bounded, model-independent context from completed local dialogue."""

import json

from harness.memory_base import CHARS_PER_TOKEN

HEADER = "[Bisheriges Gespräch]\n"


def pack(lines, byte_budget):
    """Keep fitting whole lines in priority order, skipping oversized ones."""
    selected = []
    for line in lines:
        cost = len(line.encode("utf-8"))
        if cost <= byte_budget:
            selected.append(line)
            byte_budget -= cost
    return selected


def conversation_block(turns, budget_tokens):
    lines = (json.dumps({"user": turn["user"], "assistant": turn["assistant"]},
                        ensure_ascii=False, separators=(",", ":")) + "\n" for turn in reversed(turns))
    selected = pack(lines, budget_tokens * CHARS_PER_TOKEN - len(HEADER.encode("utf-8")))
    return HEADER + "".join(reversed(selected)) if selected else ""
