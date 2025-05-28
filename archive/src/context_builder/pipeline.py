#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Context-Pipeline · v1.2
──────────────────────────────────────────────────────────────
API:  build_context(prompt: str, **knobs) -> str
"""

from __future__ import annotations
from typing import List

from orchestrator.settings import CFG
from context_builder.retriever.minirag_adapter import Retriever
from context_builder.compressor.compressor import compress
from context_builder.evaluator.sufficient_evaluator import is_context_sufficient

_retriever: Retriever | None = None
def _r() -> Retriever:
    global _retriever
    if _retriever is None:
        _retriever = Retriever(top_k=CFG.retriever_top_k)
    return _retriever

# ——————————————————————————————————————————
def build_context(
    user_prompt: str,
    *,
    ensure_sufficient: bool = True,
    top_k: int | None       = None,
) -> str:
    k        = top_k or CFG.retriever_top_k
    chunks   = _r().query(user_prompt, k=k)
    summary  = compress(chunks)

    if ensure_sufficient and not is_context_sufficient(user_prompt, summary):
        chunks   = _r().query(user_prompt, k=k * 2)
        summary  = compress(chunks)

    return (
        "### Kontext (komprimiert) ###\n"
        f"{summary}\n"
        "### Ende Kontext ###\n\n"
    )
