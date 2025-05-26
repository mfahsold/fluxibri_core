#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
ScaNN-Retriever – k-Hop ready + λ-MMR + RR-Fusion
"""
from __future__ import annotations
import json, os, threading
from pathlib import Path
from typing import Dict, List, Tuple, Protocol
import numpy as np
import scann
from sentence_transformers import SentenceTransformer
from rank_bm25 import BM25Okapi
from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG

_INDEX_DIR   = Path(CFG.context_index_dir)
_READY_KEY   = "llm:ctx:index_loaded"
_DEFAULT_TOP = CFG.retriever_top_k
_EMB_MODEL   = os.getenv("EMB_MODEL",   CFG.embedding_model)
_DEVICE      = os.getenv("EMB_DEVICE",  "cpu")
_K_HOPS      = int(os.getenv("LRAG_HOPS", 2))
_RAND_ALPHA  = float(os.getenv("LRAG_ALPHA", 0.15))
_redis = RedisHelper(CFG.redis_url)

class _RetrieverIfc(Protocol):
    def retrieve(self, q: str, top_k: int, *, hops: int = 1, alpha: float = .15) -> List[str]: ...

# ── ScaNN backend ───────────────────────────────────────
def _build_scann_retriever(mmr: bool = True) -> _RetrieverIfc:
    _IDX_FILE = _INDEX_DIR / "scann.idx"
    _META     = _INDEX_DIR / "meta.jsonl"
    _enc_lock = threading.Lock()
    _enc: SentenceTransformer | None = None
    _searcher: scann.scann_ops_pybind.ScannSearcher | None = None
    _meta: Dict[int, Dict[str, str]] | None = None
    _bm25: BM25Okapi | None = None

    def _load_encoder():
        nonlocal _enc
        if _enc is None:
            with _enc_lock:
                if _enc is None:
                    _enc = SentenceTransformer(_EMB_MODEL, device=_DEVICE)
        return _enc

    def _load_index():
        nonlocal _searcher, _meta, _bm25
        if _searcher is None:
            _searcher = scann.scann_ops_pybind.load_searcher(str(_IDX_FILE))  # ✨
            _meta, docs_for_bm25 = {}, []
            with _META.open() as fh:
                for i, line in enumerate(fh):
                    meta = json.loads(line)
                    _meta[i] = meta
                    docs_for_bm25.append(meta["text"].split())
            _bm25 = BM25Okapi(docs_for_bm25)
            _redis.client.set(_READY_KEY, "1", ex=604_800)
        return _searcher, _meta

    def _mmr(c_emb, c_txt, q_emb, k, λ=.65):
        sel, sim_q = [], c_emb @ q_emb
        sim = c_emb @ c_emb.T
        for _ in range(min(k, len(c_txt))):
            scores = [λ*sim_q[i] - (1-λ)*max(sim[i,j] for j in sel) if sel else λ*sim_q[i]
                      for i in range(len(c_txt))]
            sel.append(int(np.argmax(scores)))
        return [c_txt[i] for i in sel]

    class _ScaNNWrapper:
        def __init__(self, top_k=_DEFAULT_TOP, mmr=mmr): self.top_k, self.mmr = top_k, mmr
        def retrieve(self, query, top_k, *, hops=1, alpha=.15):
            top_k = max(top_k, self.top_k)
            enc = _load_encoder()
            searcher, meta = _load_index()
            q_emb = enc.encode(query, convert_to_numpy=True, normalize_embeddings=True,
                               truncate=True)  # 🚑
            D, I = searcher.search(q_emb, final_num_neighbors=top_k)
            cand_txt = [meta[i]["text"] for i in I]
            # RR-Fusion mit BM25
            bm25 = _bm25.get_scores(query.split())
            rr = [(i, 1/(r+1) + 1/(np.where(bm25==i, i, r+1)))
                  for r,i in enumerate(I)]
            rr.sort(key=lambda x: x[1], reverse=True)
            cand_ids = [d for d,_ in rr[:top_k]]
            cand_txt = [meta[i]["text"] for i in cand_ids]
            # optional MMR
            if self.mmr:
                cand_emb = searcher.dataset_embeddings()[cand_ids]
                cand_txt = _mmr(cand_emb, cand_txt, q_emb, top_k)
            return cand_txt
    return _ScaNNWrapper()

# ── Öffentliche Fassade ────────────────────────────────
def get_retriever(top_k=_DEFAULT_TOP, mmr=True) -> _RetrieverIfc:
    try:
        return _build_scann_retriever(mmr)
    except Exception as exc:                                # Fallback → FAISS
        from context_builder.retriever.minirag_adapter import _build_faiss_retriever
        LOG = __import__("logging").getLogger("ctx.retriever")
        LOG.warning("ScaNN unavailable (%s) – FAISS Fallback", exc)
        return _build_faiss_retriever(mmr)
