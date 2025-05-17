#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
Fast Top-k Retriever – v0.6
===========================
* shared MiniLM-Encoder (384 d)
* FAISS HNSW (index wrapped in IndexIDMap2)
* Thread-safe Lazy-Loader (fork- & thread-friendly)
* versteht sowohl  meta.json  **als auch**  line-delimited  meta.jsonl
"""

from __future__ import annotations

import json
import os
import threading
from pathlib import Path
from typing import Dict, List, Tuple

import faiss                        # type: ignore
import numpy as np                  # type: ignore
from sentence_transformers import SentenceTransformer  # type: ignore

from . import INDEX_DIR

# ────────────────────────── Runtime-Knobs (ENV-override) ──────────────────────────
EMB_MODEL     = os.getenv("EMB_MODEL", "sentence-transformers/all-MiniLM-L6-v2")
DEVICE        = os.getenv("EMB_DEVICE", "cpu")           # "cpu" | "cuda"
DEFAULT_TOP_K = int(os.getenv("RETRIEVER_TOP_K", "8"))

_IDX_PATH       = Path(os.getenv("FAISS_INDEX",     INDEX_DIR / "faiss.index"))
_META_JSON      = Path(os.getenv("FAISS_META_JSON", INDEX_DIR / "meta.json"))
_META_JSONL     = Path(os.getenv("FAISS_META_NDJSON", INDEX_DIR / "meta.jsonl"))

# ────────────────────────── Lazy-Singletons ──────────────────────────
_enc_lock = threading.Lock()
_enc: SentenceTransformer | None = None

_idx_lock = threading.Lock()
_idx: faiss.Index | None = None
_meta: Dict[int, Dict[str, str]] | None = None           # id → {file,text}

# ────────────────────────── internal helpers ─────────────────────────
def _load_encoder() -> SentenceTransformer:
    global _enc
    if _enc is None:
        with _enc_lock:
            if _enc is None:                            # double-checked
                _enc = SentenceTransformer(EMB_MODEL, device=DEVICE)
    return _enc


def _parse_meta() -> Dict[int, Dict[str, str]]:
    """
    Liefert dict(int → {file,text}), akzeptiert *meta.json* **oder** *meta.jsonl*.
    """
    if _META_JSON.exists():                             # altes Format
        return {int(k): v for k, v in json.loads(_META_JSON.read_text()).items()}

    if _META_JSONL.exists():                            # neues NDJSON
        out: Dict[int, Dict[str, str]] = {}
        with _META_JSONL.open(encoding="utf-8") as fh:
            for idx, line in enumerate(fh):
                out[idx] = json.loads(line)
        return out

    raise FileNotFoundError("Kein Meta-Sidecar neben dem FAISS-Index gefunden")


def _load_index() -> Tuple[faiss.Index, Dict[int, Dict[str, str]]]:
    global _idx, _meta
    if _idx is None or _meta is None:
        with _idx_lock:
            if _idx is None or _meta is None:
                if not _IDX_PATH.exists():
                    raise RuntimeError("FAISS-Index fehlt – bitte erst index_builder ausführen")
                _idx = faiss.read_index(str(_IDX_PATH))
                _meta = _parse_meta()
    return _idx, _meta


# ────────────────────────── Public Facade ───────────────────────────
class Retriever:
    """Thread-sicherer Cosine-Similarity-Retriever."""

    def __init__(self, *, top_k: int = DEFAULT_TOP_K) -> None:
        self.top_k = top_k
        # Child-Prozesse starten schneller, wenn Encoder erst bei Bedarf geladen wird
        self._enc:  SentenceTransformer | None = None
        self._idx:  faiss.Index | None = None
        self._meta: Dict[int, Dict[str, str]] | None = None

    # ---------- Public API -------------------------------------------------
    def query(self, text: str, k: int | None = None) -> List[str]:
        """Top-k Snippet-Texte zurückgeben."""
        k = k or self.top_k
        D, I = self._search(text, k)
        return [self._meta[i]["text"] for i in I[0] if i in self._meta]   # type: ignore[index]

    def most_similar(self, text: str, k: int | None = None
                     ) -> List[Tuple[str, float]]:
        """Debug-Helfer: (Snippet, Cosine-Score)."""
        k = k or self.top_k
        D, I = self._search(text, k)
        return [
            (self._meta[i]["text"], float(1.0 - d))                      # type: ignore[index]
            for d, i in zip(D[0], I[0]) if i in self._meta               # type: ignore[arg-type]
        ]

    # ---------- internals --------------------------------------------------
    def _search(self, text: str, k: int):
        self._ensure_loaded()
        emb = self._enc.encode(
            text,
            convert_to_numpy=True,
            normalize_embeddings=True,
        )
        return self._idx.search(np.expand_dims(emb, 0), k)

    def _ensure_loaded(self) -> None:
        if self._enc is None:                 # first call in this process
            self._enc             = _load_encoder()
            self._idx, self._meta = _load_index()


# ─── Smoke-Test ─────────────────────────────────────────────────────
if __name__ == "__main__":                           # pragma: no cover
    r = Retriever(top_k=5)
    for snip, score in r.most_similar("Redis connection helper"):
        print(f"{score:0.3f} | {snip.replace(chr(10), ' ')[:110]}…")
