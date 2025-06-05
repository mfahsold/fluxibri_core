# llm_local/retriever/builder.py
"""
Factory-Funktion, die ein Singleton des Retrievers zurückliefert.
Fällt auf Dummy zurück, wenn der echte Index nicht gebaut werden kann.
"""

from __future__ import annotations

import threading
from typing import Any, List

from llm_local.context_builder.llama_index_retriever import LlamaIndexRetriever
from llm_local.common.settings import Settings

_SINGLETON_LOCK = threading.Lock()
_retriever_instance: LlamaIndexRetriever | "DummyRetriever" | None = None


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
                try:
                    _retriever_instance = LlamaIndexRetriever(
                        data_dir or str(cfg.CTX_DOC_DIR),
                        index_path or str(cfg.CTX_PERSIST_PATH),
                    )
                except Exception:
                    _retriever_instance = DummyRetriever()
    return _retriever_instance
