"""Bounded, model-independent context from completed local dialogue."""

import json

from fluxibri.search_core import bm25_scores
from harness.memory_base import CHARS_PER_TOKEN

HEADER = "[Bisheriges Gespräch]\n"
_MIN_COMPACT_ASSISTANT_BYTES = 96
_ELLIPSIS = " … "


def pack(lines, byte_budget, *, render=str):
    """Keep fitting whole entries in priority order, skipping oversized ones."""
    selected = []
    for line in lines:
        cost = len(render(line).encode("utf-8"))
        if cost <= byte_budget:
            selected.append(line)
            byte_budget -= cost
    return selected


def _truncate_utf8(text: str, max_bytes: int) -> str:
    encoded = text.encode("utf-8")
    if len(encoded) <= max_bytes:
        return text
    return encoded[:max(0, max_bytes)].decode("utf-8", errors="ignore").rstrip()


def _excerpt_utf8(text: str, max_bytes: int) -> str:
    encoded = text.encode("utf-8")
    if len(encoded) <= max_bytes:
        return text
    marker_bytes = len(_ELLIPSIS.encode("utf-8"))
    if max_bytes <= marker_bytes + 24:
        return _truncate_utf8(text, max_bytes)
    body_budget = max_bytes - marker_bytes
    head_budget = (body_budget * 2) // 3
    tail_budget = body_budget - head_budget
    head = encoded[:head_budget].decode("utf-8", errors="ignore").rstrip()
    tail = encoded[-tail_budget:].decode("utf-8", errors="ignore").lstrip()
    if not tail:
        return _truncate_utf8(text, max_bytes)
    return head + _ELLIPSIS + tail


def _compact_assistant_line(turn, byte_budget: int) -> str:
    """Fit a turn whose ``user`` prompt fits whole by excerpting an oversized ``assistant`` reply."""
    user = str(turn.get("user") or "")
    assistant = str(turn.get("assistant") or "")
    base_cost = len((json.dumps({"user": user, "assistant": ""},
                                ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8"))
    assistant_cap = byte_budget - base_cost
    if assistant_cap < _MIN_COMPACT_ASSISTANT_BYTES:
        return ""
    for _ in range(6):
        assistant_part = _excerpt_utf8(assistant, assistant_cap)
        line = json.dumps({"user": user, "assistant": assistant_part},
                          ensure_ascii=False, separators=(",", ":")) + "\n"
        overflow = len(line.encode("utf-8")) - byte_budget
        if overflow <= 0:
            return line
        if assistant_cap <= overflow + 24:
            break
        assistant_cap -= overflow + 8
    return ""


def select_conversation(turns, budget_tokens, *, query="", excerpt_latest_assistant=False):
    """Pack dialogue history within ``budget_tokens`` and return ``(text, selected_turns)``."""
    turns = tuple(turns)
    if not turns or budget_tokens <= 0:
        return "", ()
    available_bytes = budget_tokens * CHARS_PER_TOKEN - len(HEADER.encode("utf-8"))
    if available_bytes <= 0:
        return "", ()
    lines = [json.dumps({"user": turn["user"], "assistant": turn["assistant"]},
                        ensure_ascii=False, separators=(",", ":")) + "\n" for turn in turns]
    newest = len(lines) - 1
    if excerpt_latest_assistant and len(lines[newest].encode("utf-8")) > available_bytes:
        compacted = _compact_assistant_line(turns[newest], available_bytes)
        if compacted:
            lines[newest] = compacted
    order = range(newest, -1, -1)
    if query and newest > 0:
        hits = bm25_scores(query, [turn["user"] + "\n" + turn["assistant"] for turn in turns])
        # Keep the latest exchange first for pronouns and continuations. Spend
        # the remaining room on relevant prior turns, with recency for ties.
        order = [newest, *sorted(range(newest), key=lambda index: (hits[index], index), reverse=True)]
    selected = sorted(pack(order, available_bytes, render=lines.__getitem__))
    if not selected:
        return "", ()
    return (
        HEADER + "".join(lines[index] for index in selected),
        tuple(turns[index] for index in selected),
    )


def conversation_block(turns, budget_tokens, *, query=""):
    return select_conversation(turns, budget_tokens, query=query)[0]
