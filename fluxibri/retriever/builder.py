# fluxibri/retriever/builder.py
"""Singleton factory for the retriever.

The function returns a cached instance and uses a dummy retriever if
building the real index fails.
"""

from __future__ import annotations

import threading
from typing import Any, List
import logging

from fluxibri.context_builder.llama_index_retriever import LlamaIndexRetriever
from fluxibri.common.settings import Settings
from sentence_transformers import CrossEncoder

_LOG = logging.getLogger("retriever.builder")
try:  # optional Memvid integration
    from fluxibri.context_builder.memvid_retriever import MemvidStore
except Exception:  # pragma: no cover - optional dependency
    MemvidStore = None  # type: ignore
try:  # hybrid variant
    from fluxibri.context_builder.hybrid_retriever import HybridRetriever
except Exception:  # pragma: no cover - optional dependency
    HybridRetriever = None  # type: ignore
_SINGLETON_LOCK = threading.Lock()
_retriever_instance: (
    RerankingRetriever | "DummyRetriever" | "MemvidStore" | "HybridRetriever" | None
) = None


class DummyRetriever:
    """Predictable fallback retriever when no real index exists."""

    def search(self, *_a, **_kw) -> List[Any]:  # noqa: D401
        """Return an empty list regardless of the query."""
        return []


class RerankingRetriever:
    """Wrapper applying CrossEncoder reranking to search results."""

    def __init__(self, base: Any) -> None:
        self._base = base
        cfg = Settings()
        try:
            self._ranker = CrossEncoder(cfg.RANKER_MODEL_NAME, device="cpu")
        except Exception as exc:  # pragma: no cover - optional dependency
            _LOG.warning("Ranker init failed: %s", exc)
            self._ranker = None

    def search(self, query: str, top_k: int = 5) -> List[Any]:  # noqa: D401
        results = self._base.search(query, top_k=top_k)
        if not results or self._ranker is None:
            return results

        pairs = []
        for d in results:
            text = getattr(d, "text", getattr(getattr(d, "node", None), "text", str(d)))
            pairs.append([query, text])

        try:
            scores = self._ranker.predict(pairs)
            ranked = sorted(
                zip(results, scores, strict=True), key=lambda x: x[1], reverse=True
            )
            return [r for r, _ in ranked[:top_k]]
        except Exception as exc:  # pragma: no cover - runtime safety
            _LOG.warning("Reranking failed: %s", exc)
            return results


def get_retriever(
    data_dir: str | None = None, index_path: str | None = None
) -> RerankingRetriever | DummyRetriever:
    """Return a singleton retriever, building an index on first use."""

    global _retriever_instance
    if _retriever_instance is None:
        with _SINGLETON_LOCK:
            if _retriever_instance is None:
                cfg = Settings()
                backend = cfg.CTX_STORE.lower()
                _LOG.debug("Selecting retriever backend: %s", backend)
                try:
                    if backend in {"hybrid", "parallel"} and HybridRetriever is not None:
                        _LOG.info("Using HybridRetriever backend")
                        base = HybridRetriever(
                            data_dir or str(cfg.CTX_DOC_DIR),
                            index_path or str(cfg.CTX_PERSIST_PATH),
                        )
                    elif backend == "memvid" and MemvidStore is not None:
                        _LOG.info("Using MemvidStore backend")
                        base = MemvidStore(
                            data_dir or str(cfg.CTX_DOC_DIR),
                            index_path or str(cfg.CTX_PERSIST_PATH),
                        )
                    else:
                        _LOG.info("Using LlamaIndexRetriever backend")
                        base = LlamaIndexRetriever(
                            data_dir or str(cfg.CTX_DOC_DIR),
                            index_path or str(cfg.CTX_PERSIST_PATH),
                        )
                    _retriever_instance = RerankingRetriever(base)
                except Exception as exc:
                    _LOG.warning("Retriever init failed: %s", exc)
                    _retriever_instance = DummyRetriever()
    return _retriever_instance
