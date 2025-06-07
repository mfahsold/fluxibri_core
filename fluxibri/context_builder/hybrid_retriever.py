# fluxibri/context_builder/hybrid_retriever.py
"""Hybrid retriever combining llama-index and Memvid backends."""

from __future__ import annotations

from typing import Any, List
import logging

from .llama_index_retriever import LlamaIndexRetriever

_LOG = logging.getLogger(__name__)

try:  # optional
    from .memvid_retriever import MemvidStore
except Exception:  # pragma: no cover - optional dependency missing
    MemvidStore = None  # type: ignore


class HybridRetriever:
    """Query both LlamaIndex and Memvid stores in parallel."""

    def __init__(self, data_dir: str | None = None, index_path: str | None = None):
        self._llama = LlamaIndexRetriever(data_dir, index_path)
        self._memvid = MemvidStore(data_dir, index_path) if MemvidStore is not None else None
        _LOG.info("HybridRetriever created (memvid=%s)", self._memvid is not None)

    # ------------------------------------------------------------------
    def search(self, query: str, top_k: int = 5) -> List[Any]:
        """Return merged results from both backends."""

        _LOG.debug("Hybrid search: %s", query)
        llama_res: List[Any] = []
        memvid_res: List[Any] = []

        try:
            llama_res = self._llama.search(query, top_k=top_k)
            _LOG.debug("llama results: %d", len(llama_res))
        except Exception as exc:  # pragma: no cover - best effort
            _LOG.warning("LlamaIndex search failed: %s", exc)

        if self._memvid is not None:
            try:
                memvid_res = self._memvid.search(query, top_k=top_k)
                _LOG.debug("memvid results: %d", len(memvid_res))
            except Exception as exc:  # pragma: no cover - optional backend failure
                _LOG.warning("Memvid search failed: %s", exc)
        else:
            _LOG.debug("Memvid backend not initialized")

        merged = [*llama_res, *memvid_res]
        _LOG.debug("merged results: %d", len(merged))
        return merged
