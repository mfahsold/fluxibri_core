# SPDX-License-Identifier: MIT
"""
Öffentliche API für alle Index-Builder-Varianten.

• build_faiss_index(...)   – klassischer FAISS-HNSW (+ optional PQ)
• build_minirag_index(...) – LightRAG-Graph-Builder
• build_index_auto(...)    – „intelligenter“ Wrapper (nimmt MiniRAG,
                             solange verfügbar, sonst FAISS)
"""

from .builder import build_index as build_faiss_index
from .minirag_indexer import build_index as build_minirag_index
from .auto import build_index_auto      #  ← neu exportiert

__all__ = [
    "build_faiss_index",
    "build_minirag_index",
    "build_index_auto",
]
