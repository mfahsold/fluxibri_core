#!/usr/bin/env python3
"""How much memory one turn may inject, sized by the grant from the gate.

A turn already carries one energy-scaled number: the completion budget the
gate allows it (``decision.max_tokens``). Recall is input, not a completion,
but tying it to that number keeps a low-surplus turn lean without inventing a
second set of watt thresholds - the policy stays the only owner of those
(``powergate/policy.py``). The scheduler and Ask both read the same verdict;
this module only turns it into a shape.

Depth buys more episodes and a wider share for facts. It never truncates a
fact and never replaces the own words of the task.

The same depth sizes local document extraction (``document_read``): a lean
grant reads a few pages of a long file, a deep one may read all of it.
"""
from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class Depth:
    """One recall shape: a block budget and how it is split."""

    name: str
    budget_tokens: int
    fact_share: float
    recall_k: int
    # Local extraction: how many pages a PDF may give and how many
    # characters of it reach the prompt. Plain text files are not pages,
    # so the same characters bound them.
    document_pages: int = 2
    document_chars: int = 4000


# The boundaries are the grant sizes of the reference policy (256/512/1024
# completion tokens). They are not plant thresholds: if the operator raises
# the token policy, the depths should move with it.
LEAN = Depth("lean", 360, 0.55, 3, document_pages=2, document_chars=4000)
NORMAL = Depth("normal", 900, 0.40, 6, document_pages=8, document_chars=8000)
DEEP = Depth("deep", 1200, 0.32, 10, document_pages=0, document_chars=16000)
DEFAULT = NORMAL


def depth_for_grant(max_tokens):
    """Pick a depth from the granted completion budget.

    A refused or unknown grant still gets the default shape: the answer is
    about to retry or fail, and a silently empty context would hide why.
    """
    try:
        tokens = int(max_tokens)
    except (TypeError, ValueError):
        return DEFAULT
    if tokens >= 1024:
        return DEEP
    if tokens >= 512:
        return NORMAL
    if tokens > 0:
        return LEAN
    return DEFAULT
