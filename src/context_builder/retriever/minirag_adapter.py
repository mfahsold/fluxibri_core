#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Light‑/MiniRAG‑aware Retriever · v2.0
───────────────────────────────────────────────────────────────
• Primär‑Backend  –  LightRAG‑HKU (>= 1.3)
    – k‑Hop Weighted Random Walk (§3.2 Paper)
    – optionale λ‑MMR‑Diversifikation
• Sekundär‑Backend – FAISS‑HNSW (+ BM25)  
    – Maximal‑Marginal‑Relevance im Cosine‑Space  
    – Reciprocal‑Rank‑Fusion (BM25 ∪ Vektor‑Score)

Die Public‑API bleibt stabil:

```python
from context_builder.retriever.minirag_adapter import Retriever
r = Retriever(top_k=8, mmr=True)
ctx = r.query("my prompt")
```
"""
from __future__ import annotations

import json
import os
import threading
from pathlib import Path
from typing import Dict, List, Protocol, Tuple

import numpy as np
from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from .scann_adapter import get_retriever as Retriever

# ────────────────────────── Global Settings ──────────────────────────
_INDEX_DIR = Path(CFG.context_index_dir)
_READY_KEY = "llm:ctx:index_loaded"
_DEFAULT_TOP = CFG.retriever_top_k

_EMB_MODEL = os.getenv("EMB_MODEL", CFG.embedding_model)
_DEVICE = os.getenv("EMB_DEVICE", "cpu")

# k‑Hop / Random‑Walk‑Parameter (nur LightRAG)
_K_HOPS = int(os.getenv("LRAG_HOPS", "2"))
_RAND_ALPHA = float(os.getenv("LRAG_ALPHA", "0.15"))  # restart‑prob

_redis = RedisHelper(CFG.redis_url)

# ══════════════════════ LightRAG‑Backend ═════════════════════════════
class _GraphRetriever(Protocol):
    """Gemeinsame Schnittstelle für LightRAG‑ und FAISS‑Backends."""

    def retrieve(
        self,
        query: str,
        top_k: int,
        *,
        hops: int = 1,
        alpha: float = 0.15,
    ) -> List[str]:
        ...


def _try_lightrag() -> _GraphRetriever | None:  # pragma: no cover
    """Versucht den LightRAG‑Graphen zu laden – ansonsten *None*."""

    try:
        from lightrag_hku.graph import LightRAGIndexer, LightRAGRetriever  # type: ignore
    except Exception:
        # Paket nicht installiert oder älter als 1.3
        return None

    graph_path = _INDEX_DIR / "lightrag.graph"
    if not graph_path.exists():
        return None

    retr = LightRAGRetriever(LightRAGIndexer.load(str(graph_path)))  # type: ignore[arg-type]
    _redis.client.set(_READY_KEY, "1", ex=604_800)  # 7 Tage ready‑Flag
    return retr  # type: ignore[return-value]


# ═════════════════════════ FAISS‑Fallback ════════════════════════════

def _build_faiss_retriever(*, mmr: bool = True) -> _GraphRetriever:  # noqa: C901 – komplex aber in sich gekapselt
    import faiss  # type: ignore
    from rank_bm25 import BM25Okapi  # type: ignore – lightweight, pure‑py
    from sentence_transformers import SentenceTransformer  # type: ignore

    _IDX_FILE = Path(os.getenv("FAISS_INDEX", _INDEX_DIR / "faiss.index"))
    _META_FILE = Path(os.getenv("FAISS_META_JSON", _INDEX_DIR / "meta.jsonl"))

    # ---------- Thread‑sichere Singletons ----------
    _enc_lock, _idx_lock = threading.Lock(), threading.Lock()
    _enc: SentenceTransformer | None = None
    _idx: faiss.Index | None = None
    _meta: Dict[int, Dict[str, str]] | None = None
    _bm25: BM25Okapi | None = None

    # ---------------- internal loader ----------------
    def _load_encoder() -> SentenceTransformer:
        nonlocal _enc
        if _enc is None:
            with _enc_lock:
                if _enc is None:
                    _enc = SentenceTransformer(_EMB_MODEL, device=_DEVICE)
        return _enc

    def _load_index() -> Tuple[faiss.Index, Dict[int, Dict[str, str]]]:
        nonlocal _idx, _meta, _bm25
        if _idx is None or _meta is None:
            with _idx_lock:
                if _idx is None:
                    _idx = faiss.read_index(str(_IDX_FILE))
                    _meta = {}
                    corpus: List[List[str]] = []
                    with _META_FILE.open("r", encoding="utf-8") as fh:
                        for i, line in enumerate(fh):
                            meta = json.loads(line)
                            _meta[i] = meta
                            corpus.append(meta["text"].split())
                    _bm25 = BM25Okapi(corpus)
                    _redis.client.set(_READY_KEY, "1", ex=604_800)
        # mypy – *_meta ist hier garantiert gefüllt
        return _idx, _meta  # type: ignore[return-value]

    # ---------------- Hilfs‑Funktionen ----------------
    def _mmr(
        cand_emb: np.ndarray,
        cand_txt: List[str],
        q_emb: np.ndarray,
        k: int,
        λ: float = 0.65,
    ) -> List[str]:
        """Greedy λ‑MMR auf normalisierten Embeddings."""
        selected: List[int] = []
        sim_q = cand_emb @ q_emb  # (n,)
        sim = cand_emb @ cand_emb.T  # (n,n)

        for _ in range(min(k, len(cand_txt))):
            scores = [
                λ * sim_q[i] - (1 - λ) * max(sim[i, j] for j in selected) if selected else λ * sim_q[i]
                for i in range(len(cand_txt))
            ]
            idx = int(np.argmax(scores))
            selected.append(idx)
        return [cand_txt[i] for i in selected]

    # ---------------- Wrapper‑Klasse ----------------
    class _FAISSWrapper:
        def __init__(self, *, top_k: int = _DEFAULT_TOP, enable_mmr: bool = mmr) -> None:
            self._top_k = top_k
            self._enable_mmr = enable_mmr
            self._enc: SentenceTransformer | None = None
            self._idx: faiss.Index | None = None
            self._meta: Dict[int, Dict[str, str]] | None = None
            self._bm25: BM25Okapi | None = None

        # ---------- Public API ----------
        def retrieve(
            self,
            query: str,
            top_k: int,
            *,
            hops: int = 1,  # ignored
            alpha: float = 0.15,  # ignored
        ) -> List[str]:
            top_k = max(top_k, self._top_k)
            self._ensure_loaded()

            # Embedding‑Suche
            q_emb = self._enc.encode(query, convert_to_numpy=True, normalize_embeddings=True, truncate=True)  # type: ignore[arg-type]
            _, I = self._idx.search(np.expand_dims(q_emb, 0), top_k)
            cand_ids = [int(i) for i in I[0] if i != -1 and i in self._meta]  # ‑1 wenn weniger als k Treffer
            cand_txt = [self._meta[i]["text"] for i in cand_ids]

            # BM25 Scores (Re‑Rank & RRF)
            bm25_scores = self._bm25.get_scores(query.split())  # type: ignore[arg-type]
            fusion: List[Tuple[int, float]] = []
            for rank, doc_id in enumerate(cand_ids):
                vect_score = 1 / (rank + 1)
                bm_score = 1 / (bm25_scores[doc_id] + 1)
                fusion.append((doc_id, vect_score + bm_score))
            fusion.sort(key=lambda x: x[1], reverse=True)
            cand_ids = [d for d, _ in fusion[:top_k]]
            cand_txt = [self._meta[i]["text"] for i in cand_ids]

            # Optional: MMR‑Diversifikation
            if self._enable_mmr and len(cand_txt) > 1:
                cand_emb = np.asarray([self._idx.reconstruct(i) for i in cand_ids])
                cand_txt = _mmr(cand_emb, cand_txt, q_emb, top_k)
            return cand_txt

        # ---------- intern ----------
        def _ensure_loaded(self):
            if self._enc is None:
                self._enc = _load_encoder()
                self._idx, self._meta = _load_index()
                self._bm25 = _bm25  # type: ignore[attr-defined]

    return _FAISSWrapper()


# ═════════════════════════ Public Facade ════════════════════════════
class Retriever:
    """High‑Level Facade – wählt LightRAG oder FAISS zur Laufzeit."""

    def __init__(self, *, top_k: int = _DEFAULT_TOP, mmr: bool = True) -> None:
        self._backend: _GraphRetriever = _try_lightrag() or _build_faiss_retriever(mmr=mmr)
        self._top_k = top_k

    # ---------------- API ----------------
    def query(self, text: str, *, k: int | None = None) -> List[str]:
        k = k or self._top_k
        return self._backend.retrieve(text, top_k=k, hops=_K_HOPS, alpha=_RAND_ALPHA)


# ════════════════════════ Quick Smoke‑Test ══════════════════════════
if __name__ == "__main__":  # pragma: no cover
    import pprint

    r = Retriever(top_k=5)
    docs = r.query("Redis connection helper")
    pprint.pp(docs)
