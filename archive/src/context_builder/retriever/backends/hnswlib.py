#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Reiner HNSW-Fallback (hnswlib 0.8 Wheels für CPython 3.11 verfügbar).
Index-Datei: «hnsw.bin» + JSON-Sidecar «meta.jsonl».
"""

from __future__ import annotations
import json, os
from pathlib import Path
from typing import List
import hnswlib, numpy as np
from sentence_transformers import SentenceTransformer  # type: ignore
from orchestrator.settings import CFG

_DIR      = Path(CFG.context_index_dir)
_IDXBIN   = _DIR / "hnsw.bin"
_META     = _DIR / "meta.jsonl"
_EMBMOD   = os.getenv("EMB_MODEL", CFG.embedding_model)
_DEVICE   = os.getenv("EMB_DEVICE", "cpu")

class HNSWBackend:
    def __init__(self, *, top_k: int = CFG.retriever_top_k) -> None:
        if not _IDXBIN.exists():
            raise RuntimeError("kein HNSW-Index vorhanden")
        self._index = hnswlib.Index(space="cosine", dim=768)  # dim dummy, wird geladen
        self._index.load_index(str(_IDXBIN), max_elements=0)
        self._index.set_ef(200)
        self._txt: List[str] = [
            json.loads(line)["text"] for line in _META.open()
        ]
        self._enc  = SentenceTransformer(_EMBMOD, device=_DEVICE)
        self._top_k = top_k

    def retrieve(self, query: str, k: int,
                 *, hops: int = 1, alpha: float = .15) -> List[str]:
        k = max(k, self._top_k)
        q = self._enc.encode(query, convert_to_numpy=True,
                             normalize_embeddings=True, truncate=True)
        ids, _ = self._index.knn_query(q, k=k)
        return [self._txt[i] for i in ids[0]]
