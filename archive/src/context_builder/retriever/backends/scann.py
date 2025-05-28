#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
ScaNN-Backend (nur Linux, da Google-Wheels).
Wird vom Factory-Loader übersprungen, wenn Import fehlschlägt.
"""
from __future__ import annotations
import json, os
from pathlib import Path
from typing import List

import numpy as np
from orchestrator.settings import CFG

try:
    import scann.scann_ops_pybind  # type: ignore
    from sentence_transformers import SentenceTransformer  # type: ignore
except Exception as exc:           # pragma: no cover
    raise RuntimeError("ScaNN nicht verfügbar") from exc

_INDEX   = Path(CFG.context_index_dir)
_META    = _INDEX / "meta.jsonl"
_SCANN   = _INDEX / "scann.index"
_EMBMOD  = os.getenv("EMB_MODEL", CFG.embedding_model)
_DEVICE  = os.getenv("EMB_DEVICE", "cpu")

class ScaNNBackend:
    def __init__(self, *, top_k: int = CFG.retriever_top_k) -> None:
        self.top_k = top_k
        self._chunks: List[str] = []
        if _SCANN.exists():
            self._searcher = scann.scann_ops_pybind.load_searcher(str(_SCANN))
            with _META.open() as fh:
                self._chunks = [json.loads(l)["text"] for l in fh]
        else:
            self._build()

    # -------- PUBLIC --------
    def retrieve(self, query: str, k: int,
                 *, hops: int = 1, alpha: float = .15) -> List[str]:
        k = max(k, self.top_k)
        enc = SentenceTransformer(_EMBMOD, device=_DEVICE)
        q   = enc.encode(query, convert_to_numpy=True,
                         normalize_embeddings=True, truncate=True)
        idx, _ = self._searcher.search(q, final_num_neighbors=k)
        return [self._chunks[i] for i in idx]

    # -------- intern --------
    def _build(self) -> None:
        vecs, self._chunks = [], []
        with _META.open() as fh:
            for line in fh:
                meta = json.loads(line)
                self._chunks.append(meta["text"])
                vecs.append(meta["emb"])
        mat = np.asarray(vecs, dtype="float32")
        self._searcher = (
            scann.scann_ops_pybind.builder(mat, 10, "dot_product")
            .tree(num_leaves=200, num_leaves_to_search=100,
                  training_sample_size=25_000)
            .score_ah(2, anisotropic_quantization_threshold=.2)
            .reorder(50).create_pybind()
        )
        self._searcher.serialize(str(_SCANN))
