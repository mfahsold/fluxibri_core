#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
Fast Top-k Retriever  v0.7
─────────────────────────────────────────────────────────────
* MiniLM encoder (384d) – lazy singleton
* FAISS HNSW + IDMap2
* Signals “index loaded” in Redis => run_all can really wait.
"""
from __future__ import annotations

import json, os, threading
from pathlib import Path
from typing import Dict, List, Tuple

import faiss, numpy as np                             # type: ignore
from sentence_transformers import SentenceTransformer # type: ignore

from orchestrator.settings import CFG
from api_clients.redis_helper import RedisHelper

# ── paths & env -------------------------------------------------------
INDEX_DIR      = Path(CFG.context_index_dir)
_EMB_MODEL     = os.getenv("EMB_MODEL", CFG.embedding_model)
_DEVICE        = os.getenv("EMB_DEVICE", "cpu")
_DEFAULT_TOP_K = CFG.retriever_top_k

_IDX_PATH   = Path(os.getenv("FAISS_INDEX",     INDEX_DIR / "faiss.index"))
_META_JSON  = Path(os.getenv("FAISS_META_JSON", INDEX_DIR / "meta.json"))
_META_JSONL = Path(os.getenv("FAISS_META_NDJSON", INDEX_DIR / "meta.jsonl"))
_READY_KEY  = "llm:ctx:index_loaded"

_redis = RedisHelper(CFG.redis_url)       # used once

# ── lazy singletons ---------------------------------------------------
_enc_lock, _idx_lock = threading.Lock(), threading.Lock()
_enc:  SentenceTransformer | None = None
_idx:  faiss.Index | None = None
_meta: Dict[int, Dict[str, str]] | None = None


def _load_encoder() -> SentenceTransformer:
    global _enc
    if _enc is None:
        with _enc_lock:
            if _enc is None:
                _enc = SentenceTransformer(_EMB_MODEL, device=_DEVICE)
    return _enc


def _parse_meta() -> Dict[int, Dict[str, str]]:
    if _META_JSON.exists():
        return {int(k): v for k, v in json.loads(_META_JSON.read_text()).items()}
    if _META_JSONL.exists():
        out: Dict[int, Dict[str, str]] = {}
        with _META_JSONL.open(encoding="utf-8") as fh:
            for idx, line in enumerate(fh):
                out[idx] = json.loads(line)
        return out
    raise FileNotFoundError("No meta side-car (json/jsonl) next to FAISS index")


def _load_index() -> Tuple[faiss.Index, Dict[int, Dict[str, str]]]:
    global _idx, _meta
    if _idx is None or _meta is None:
        with _idx_lock:
            if _idx is None or _meta is None:
                if not _IDX_PATH.exists():
                    raise RuntimeError("FAISS index missing – run index_builder")
                _idx  = faiss.read_index(str(_IDX_PATH))
                _meta = _parse_meta()
                try:
                    _redis.client.set(_READY_KEY, "1", ex=604800)   # one week
                except Exception:                                   # noqa: BLE001
                    pass
    return _idx, _meta

# ── public facade -----------------------------------------------------
class Retriever:
    """Thread-safe cosine-similarity retriever."""

    def __init__(self, *, top_k: int = _DEFAULT_TOP_K) -> None:
        self.top_k = top_k
        self._enc:  SentenceTransformer | None = None
        self._idx:  faiss.Index | None = None
        self._meta: Dict[int, Dict[str, str]] | None = None

    # — API —
    def query(self, text: str, k: int | None = None) -> List[str]:
        k = k or self.top_k
        D, I = self._search(text, k)
        return [self._meta[i]["text"] for i in I[0] if i in self._meta]  # type: ignore[index]

    def most_similar(
        self, text: str, k: int | None = None
    ) -> List[Tuple[str, float]]:
        k = k or self.top_k
        D, I = self._search(text, k)
        return [
            (self._meta[i]["text"], float(1.0 - d))                  # type: ignore[index]
            for d, i in zip(D[0], I[0]) if i in self._meta
        ]

    # — internals —
    def _search(self, text: str, k: int):
        self._ensure_loaded()
        emb = self._enc.encode(text, convert_to_numpy=True,
                               normalize_embeddings=True)
        return self._idx.search(np.expand_dims(emb, 0), k)

    def _ensure_loaded(self) -> None:
        if self._enc is None:
            self._enc             = _load_encoder()
            self._idx, self._meta = _load_index()


if __name__ == "__main__":                        # pragma: no cover
    R = Retriever(top_k=5)
    for snip, score in R.most_similar("Redis connection helper"):
        print(f"{score:0.3f} | {snip[:100].replace(chr(10), ' ')}…")
