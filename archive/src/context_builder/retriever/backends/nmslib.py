#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
NMSLIB-Backend (nur wenn nmslib-metabrainz ≥ 2.1.3 importierbar).
"""

from __future__ import annotations
import json, os
from pathlib import Path
from typing import List
import numpy as np
from orchestrator.settings import CFG

try:
    import nmslib                      # type: ignore
    from sentence_transformers import SentenceTransformer  # type: ignore
except Exception as exc:               # pragma: no cover
    raise RuntimeError("nmslib nicht verfügbar") from exc

_DIR     = Path(CFG.context_index_dir)
_IDX_FAISS= _DIR / "faiss.index"
_META    = _DIR / "meta.jsonl"
_EMBMOD  = os.getenv("EMB_MODEL", CFG.embedding_model)

class NMSLIBBackend:
    def __init__(self, *, top_k: int = CFG.retriever_top_k) -> None:
        import faiss                    # lazy, kann fehlen → RuntimeError
        fi = faiss.read_index(str(_IDX_FAISS))
        vecs = np.vstack([fi.reconstruct(i) for i in range(fi.ntotal)])
        self._txt = [json.loads(l)["text"] for l in _META.open()]
        self._idx = nmslib.init(method="hnsw", space="cosinesimil")
        self._idx.addDataPointBatch(vecs.astype("float32"))
        self._idx.createIndex({'M': 32, 'efConstruction': 200}, print_progress=False)
        self._idx.setQueryTimeParams({'efSearch': 200})
        self._enc = SentenceTransformer(_EMBMOD, device="cpu")
        self._top_k = top_k

    def retrieve(self, query: str, k: int,
                 *, hops: int = 1, alpha: float = .15) -> List[str]:
        k = max(k, self._top_k)
        q = self._enc.encode(query, convert_to_numpy=True,
                             normalize_embeddings=True, truncate=True)
        ids, _ = self._idx.knnQuery(q, k=k)
        return [self._txt[i] for i in ids if i < len(self._txt)]
