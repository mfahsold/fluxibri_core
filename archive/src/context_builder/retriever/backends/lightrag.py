#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Graph-Retriever – LightRAG-HKU ≥ 0.3
Funktioniert rein in Python (keine Native-Builds).
"""

from __future__ import annotations
from pathlib import Path
from typing import List
import os, logging

from orchestrator.settings import CFG

_LOG      = logging.getLogger(__name__)
_INDEXDIR = Path(CFG.context_index_dir)
_EMBDEV   = os.getenv("EMB_DEVICE", "cpu")

class LightRAGBackend:                                   # Public
    def __init__(self, *, top_k: int = CFG.retriever_top_k) -> None:
        try:
            from lightrag_hku.graph import (
                LightRAGIndexer, LightRAGRetriever         # type: ignore
            )
        except Exception as exc:
            raise RuntimeError("LightRAG SDK fehlt") from exc

        gfile = _INDEXDIR / "lightrag.graph"
        if not gfile.exists():
            raise RuntimeError("kein LightRAG-Graph gefunden")

        self._retr = LightRAGRetriever(
            LightRAGIndexer.load(str(gfile))
        )
        self._top_k = top_k
        _LOG.info("LightRAG-Backend bereit ✔")

    def retrieve(self, query: str, k: int,
                 *, hops: int = 2, alpha: float = 0.15) -> List[str]:
        k = max(k, self._top_k)
        return self._retr(query,  k, hops=hops, alpha=alpha)      # type: ignore[call-arg]
