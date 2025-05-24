#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
Context-Pipeline  v1.0
─────────────────────────────────────────────────────────────
Kapselt Retriever → Kompressor → (LLM-)Evaluator in *einem* Sync-Call.

build_context(prompt: str) -> str     # öffentliche Funktion
"""
from __future__ import annotations

from typing import List

# lokale Imports (lazy – erst bei Aufruf benötigt)
from context_builder.retriever.minirag_adapter import Retriever
from context_builder.compressor.compressor import compress
from context_builder.evaluator.sufficient_evaluator import is_context_sufficient
from orchestrator.settings import CFG

# Singleton – damit nur ein Retriever pro Worker-Prozess existiert
_retriever: Retriever | None = None


def _get_retriever() -> Retriever:  # pragma: no cover
    global _retriever
    if _retriever is None:
        _retriever = Retriever(top_k=CFG.retriever_top_k)
    return _retriever


def build_context(user_prompt: str, *, ensure_sufficient: bool = True) -> str:
    """
    1.  Top-k Chunks via MiniRAG-Retriever  
    2.  adaptive Kompression (Bullets/Triples/Text-vs-Code)  
    3.  optionale Suffizienz-Prüfung mit Phi-3 (Nachziehen falls nötig)
    """
    retriever = _get_retriever()

    # Erstes Retrieval
    chunks: List[str] = retriever.query(user_prompt)
    summary = compress(chunks)

    # Optional: LLM-gestützter Suffizienz-Check
    if ensure_sufficient and not is_context_sufficient(user_prompt, summary):
        # nächstes k verdoppeln (simple Heuristik)
        chunks = retriever.query(user_prompt, k=CFG.retriever_top_k * 2)
        summary = compress(chunks)

    # final formatiertes Präfix
    return (
        "### Kontext (komprimiert) ###\n"
        f"{summary}\n"
        "### Ende Kontext ###\n\n"
    )
