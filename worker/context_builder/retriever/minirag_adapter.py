#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
MiniRAG-aware Retriever  v1.0
──────────────────────────────────────────────────────────────
• tries to import VITA-Group/MiniRAG -> graph-based retrieval
• if not installed -> falls back to classic FAISS/Sentence-Transformers
"""

from __future__ import annotations
import os, json, threading
from pathlib import Path
from typing import Dict, List, Tuple, Protocol

import numpy as np

from orchestrator.settings import CFG
from api_clients.redis_helper import RedisHelper

# ── common settings ──────────────────────────────────────────
_INDEX_DIR   = Path(CFG.context_index_dir)
_READY_KEY   = "llm:ctx:index_loaded"
_DEFAULT_TOP = CFG.retriever_top_k
_EMB_MODEL   = os.getenv("EMB_MODEL", CFG.embedding_model)
_DEVICE      = os.getenv("EMB_DEVICE", "cpu")

_redis = RedisHelper(CFG.redis_url)

# ---------------------------------------------------------------------
# 1)  mini-rag path  (will be used when import succeeds)
# ---------------------------------------------------------------------
class _MiniRAGIfc(Protocol):
    def retrieve(self, query: str, top_k: int) -> List[str]: ...

def _try_minirag() -> _MiniRAGIfc | None:          # pragma: no cover
    try:
        from minirag import MiniRAGIndexer, MiniRAGRetriever          # type: ignore
    except Exception:  # module not found or repo incomplete
        return None

    # MiniRAG keeps both index & meta in a single .mr file – we store it next to faiss
    mr_path = _INDEX_DIR / "minirag_graph.mr"
    if not mr_path.exists():
        return None                                                   # fall back

    retriever = MiniRAGRetriever(MiniRAGIndexer.load(mr_path))
    return retriever                                                  # type: ignore[arg-type]

# ---------------------------------------------------------------------
# 2)  FAISS fall-back  (unchanged logic – but wrapped in same protocol)
# ---------------------------------------------------------------------
def _build_faiss_retriever() -> _MiniRAGIfc:
    import faiss,                 json as _json                       # type: ignore
    from sentence_transformers import SentenceTransformer             # type: ignore

    _IDX_PATH   = Path(os.getenv("FAISS_INDEX", _INDEX_DIR / "faiss.index"))
    _META_PATH  = Path(os.getenv("FAISS_META_JSON", _INDEX_DIR / "meta.jsonl"))

    # lazy singletons --------------------------------------------------
    _enc_lock, _idx_lock = threading.Lock(), threading.Lock()
    _enc: SentenceTransformer | None = None
    _idx: faiss.Index | None = None
    _meta: Dict[int, Dict[str, str]] | None = None

    def _load_encoder() -> SentenceTransformer:
        nonlocal _enc
        if _enc is None:
            with _enc_lock:
                if _enc is None:
                    _enc = SentenceTransformer(_EMB_MODEL, device=_DEVICE)
        return _enc

    def _load_index() -> Tuple[faiss.Index, Dict[int, Dict[str, str]]]:
        nonlocal _idx, _meta
        if _idx is None or _meta is None:
            with _idx_lock:
                if _idx is None:
                    _idx = faiss.read_index(str(_IDX_PATH))
                    _meta = {}
                    with _META_PATH.open(encoding="utf-8") as fh:
                        for i, line in enumerate(fh):
                            _meta[i] = json.loads(line)
                    _redis.client.set(_READY_KEY, "1", ex=604800)
        return _idx, _meta

    class _FAISSWrapper:                                            # noqa: D401
        """same interface as MiniRAG retriever"""

        def __init__(self, top_k: int = _DEFAULT_TOP) -> None:
            self.top_k = top_k
            self._enc, self._idx, self._meta = None, None, None

        def retrieve(self, query: str, top_k: int | None = None) -> List[str]:
            k = top_k or self.top_k
            self._ensure_loaded()
            emb  = self._enc.encode(query, convert_to_numpy=True, normalize_embeddings=True)
            D,I = self._idx.search(np.expand_dims(emb,0), k)
            return [self._meta[i]["text"] for i in I[0] if i in self._meta]   # type: ignore[index]

        # helpers -----------------
        def _ensure_loaded(self):
            if self._enc is None:
                self._enc       = _load_encoder()
                self._idx,_meta = _load_index()

    return _FAISSWrapper()

# ---------------------------------------------------------------------
# 3)  public Retriever façade – delegates to whichever backend is alive
# ---------------------------------------------------------------------
class Retriever:
    """
    • `.query(text, k)` returns list[str]  — identical signature
    • automatically upgrades to MiniRAG when repo installed + graph exists
    """

    def __init__(self, top_k: int = _DEFAULT_TOP) -> None:
        self._backend: _MiniRAGIfc = _try_minirag() or _build_faiss_retriever()
        self._top_k = top_k

    # exposed API ------------------------------------------------------
    def query(self, text: str, k: int | None = None) -> List[str]:
        return self._backend.retrieve(text, top_k = k or self._top_k)

# quick smoke-test -----------------------------------------------------
if __name__ == "__main__":                                           # pragma: no cover
    R = Retriever(top_k=3)
    for snip in R.query("Redis connection helper"):        # noqa: D401
        print(snip[:80].replace("\n"," ")+"…")
