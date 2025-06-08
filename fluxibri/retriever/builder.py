# fluxibri/retriever/builder.py
"""Singleton factory for the retriever.

The function returns a cached instance and uses a dummy retriever if
building the real index fails.
"""

from __future__ import annotations

import threading
from typing import Any, List
import logging

_LOG = logging.getLogger("retriever.builder")

from fluxibri.context_builder.llama_index_retriever import LlamaIndexRetriever
try:  # optional Memvid integration
    from fluxibri.context_builder.memvid_retriever import MemvidStore
except Exception:  # pragma: no cover - optional dependency
    MemvidStore = None  # type: ignore
try:  # hybrid variant
    from fluxibri.context_builder.hybrid_retriever import HybridRetriever
except Exception:  # pragma: no cover - optional dependency
    HybridRetriever = None  # type: ignore
from fluxibri.common.settings import Settings

_SINGLETON_LOCK = threading.Lock()
_retriever_instance: (
    LlamaIndexRetriever | "DummyRetriever" | "MemvidStore" | "HybridRetriever" | None
) = None


class DummyRetriever:
    """Predictable fallback retriever when no real index exists."""

    def search(self, *_a, **_kw) -> List[Any]:  # noqa: D401
        """Return an empty list regardless of the query."""
        return []


def get_retriever(
    data_dir: str | None = None, index_path: str | None = None
) -> LlamaIndexRetriever | DummyRetriever:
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
                        _retriever_instance = HybridRetriever(
                            data_dir or str(cfg.CTX_DOC_DIR),
                            index_path or str(cfg.CTX_PERSIST_PATH),
                        )
                    elif backend == "memvid" and MemvidStore is not None:
                        _LOG.info("Using MemvidStore backend")
                        _retriever_instance = MemvidStore(
                            data_dir or str(cfg.CTX_DOC_DIR),
                            index_path or str(cfg.CTX_PERSIST_PATH),
                        )
                    else:
                        _LOG.info("Using LlamaIndexRetriever backend")
                        _retriever_instance = LlamaIndexRetriever(
                            data_dir or str(cfg.CTX_DOC_DIR),
                            index_path or str(cfg.CTX_PERSIST_PATH),
                        )
                except Exception as exc:
                    _LOG.warning("Retriever init failed: %s", exc)
                    _retriever_instance = DummyRetriever()
    return _retriever_instance
