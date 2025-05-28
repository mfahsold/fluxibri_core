#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
FAISS-Backend (HNSW + Flat) – lädt nur, wenn faiss-cpu importierbar ist.
"""

from __future__ import annotations
from pathlib import Path
from typing import Dict, List, Tuple
import json, os, threading, logging, numpy as np

from orchestrator.settings import CFG

try:
    import faiss  # type: ignore
except Exception as exc:                 # pragma: no cover
    raise RuntimeError("faiss-cpu nicht verfügbar") from exc

from rank_bm25 import BM25Okapi          # type: ignore
from sentence_transformers import SentenceTransformer  # type: ignore

_LOG       = logging.getLogger(__name__)
_IDX_FILE  = Path(CFG.context_index_dir) / "faiss.index"
_META_FILE = Path(CFG.context_index_dir) / "meta.jsonl"
_EMB_MODEL = os.getenv("EMB_MODEL", CFG.embedding_model)
_DEVICE    = os.getenv("EMB_DEVICE", "cpu")

class FaissBackend:
    def __init__(self, *, top_k: int = CFG.retriever_top_k,
                 mmr: bool = True) -> None:
        self._top_k  = top_k
        self._mmr    = mmr
        self._lock   = threading.Lock()
        self._enc: SentenceTransformer | None     = None
        self._idx: faiss.Index | None             = None
        self._meta: Dict[int, Dict[str, str]] | None = None
        self._bm25: BM25Okapi | None              = None

    # -------- PUBLIC --------
    def retrieve(self, query: str, k: int,
                 *, hops: int = 1, alpha: float = .15) -> List[str]:
        k = max(k, self._top_k)
        self._ensure_loaded()
        q_emb = self._enc.encode(       # type: ignore[attr-defined]
            query, convert_to_numpy=True,
            normalize_embeddings=True, truncate=True
        )
        _, I = self._idx.search(np.expand_dims(q_emb, 0), k)      # type: ignore[attr-defined]
        cand_ids = [int(i) for i in I[0] if i != -1 and i in self._meta]
        texts    = [self._meta[i]["text"] for i in cand_ids]

        # BM25-RRF Fusion
        scores_bm25 = self._bm25.get_scores(query.split())        # type: ignore[attr-defined]
        fused = sorted(
            ((doc, 1/(r+1) + 1/(scores_bm25[doc]+1))
             for r, doc in enumerate(cand_ids)),
            key=lambda x: x[1], reverse=True)[:k]
        cand_ids = [d for d, _ in fused]
        texts    = [self._meta[i]["text"] for i in cand_ids]

        if self._mmr and len(texts) > 1:
            embs  = np.asarray([self._idx.reconstruct(i) for i in cand_ids])  # type: ignore[attr-defined]
            texts = self._mmr_diversify(embs, texts, q_emb, k)
        return texts

    # -------- intern --------
    def _ensure_loaded(self) -> None:
        if self._idx is not None:
            return
        with self._lock:
            if self._idx is not None:
                return
            self._idx  = faiss.read_index(str(_IDX_FILE))
            self._meta = {}
            corpus: List[List[str]] = []
            with _META_FILE.open() as fh:
                for i, line in enumerate(fh):
                    m = json.loads(line)
                    self._meta[i] = m
                    corpus.append(m["text"].split())
            self._bm25 = BM25Okapi(corpus)
            self._enc  = SentenceTransformer(_EMB_MODEL, device=_DEVICE)
            _LOG.info("FAISS-Backend geladen ✔")

    def _mmr_diversify(self, cand_emb: np.ndarray, cand_txt: List[str],
                       q_emb: np.ndarray, k: int, lam: float = .65) -> List[str]:
        sel: List[int] = []
        sim_q = cand_emb @ q_emb
        sim   = cand_emb @ cand_emb.T
        for _ in range(min(k, len(cand_txt))):
            scores = [lam*sim_q[i] - (1-lam)*max(sim[i,j] for j in sel)
                      if sel else lam*sim_q[i]
                      for i in range(len(cand_txt))]
            sel.append(int(np.argmax(scores)))
        return [cand_txt[i] for i in sel]
