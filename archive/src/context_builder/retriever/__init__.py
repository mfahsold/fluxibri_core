#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Factory-Loader für Retriever-Backends.

Nutzt die Import-Strings in _ORDER und liefert die erste
funktionsfähige Implementierung.
"""

from __future__ import annotations
from importlib import import_module
from typing import Protocol, List

class Backend(Protocol):               # IDE-/mypy-Hint
    def retrieve(self, query: str, k: int,
                 *, hops: int = 1, alpha: float = 0.15) -> list[str]: ...

_ORDER: dict[str, str] = {
    "lightrag": "context_builder.retriever.backends.lightrag:LightRAGBackend",
    "scann":    "context_builder.retriever.backends.scann:ScaNNBackend",
    "faiss":    "context_builder.retriever.backends.faiss_hnsw:FaissBackend",
    "hnswlib":  "context_builder.retriever.backends.hnswlib:HNSWBackend",
    "nmslib":   "context_builder.retriever.backends.nmslib:NMSLIBBackend",
}

def _load(path: str) -> Backend | None:
    mod, cls = path.split(":")
    try:
        return getattr(import_module(mod), cls)()        # type: ignore[return-value]
    except Exception:                                    # ImportError, RuntimeError …
        return None

def get_backend(preferences: List[str] | None = None) -> Backend:
    prefs = preferences or list(_ORDER.keys())
    for key in prefs:
        impl = _load(_ORDER[key])
        if impl:
            return impl
    raise RuntimeError("keiner der Retriever-Backends ist verfügbar!")
