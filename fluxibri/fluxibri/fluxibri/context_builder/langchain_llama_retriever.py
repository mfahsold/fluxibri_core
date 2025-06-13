# fluxibri/context_builder/langchain_llama_retriever.py
"""
LangChain-compatible retriever that initializes correctly **even without**
LangChain or FAISS installed.
The unit tests monkeypatch the symbols `FAISS` and `HuggingFaceEmbeddings`
directly on this module, so dummy classes exist here in case the import fails.
"""

from __future__ import annotations

from typing import Any, List

# ––– Soft-Import LangChain-Komponenten –––––––––––––––––––––––––––––––
try:
    from langchain.vectorstores import FAISS  # type: ignore
    from langchain.embeddings import HuggingFaceEmbeddings  # type: ignore

    _LC_OK = True
except Exception:  # pragma: no cover  – no LangChain installation present
    _LC_OK = False

    class FAISS:  # type: ignore
        """Minimal placeholder overridden by the tests."""

        @classmethod
        def from_documents(cls, *a, **kw):  # noqa: D401
            return cls()

        def as_retriever(self, **_kw):
            return None

    class HuggingFaceEmbeddings:  # type: ignore
        def __init__(self, *_, **__): ...
        def embed_documents(self, *_a, **_kw):
            return []


# ––– Fabrik-Funktion ––––––––––––––––––––––––––––––––––––––––––––––
def get_langchain_retriever() -> Any:  # noqa: D401
    """
    Return an object consumed by
    ``fluxibri.orchestrator.core.generate_response(..., use_langchain=True)``
    as retriever.

    * Without LangChain installed → ``None`` (dummy). The tests then patch
      ``FAISS.as_retriever``.
    * With LangChain → real retriever built from tiny dummy documents.
    """
    if not _LC_OK:
        return None  # Dummy – tests handle the patching

    # Minimales Dokument-Stub (reicht LangChain zum Initialisieren)
    docs: List[Any] = [{"page_content": "dummy"}]

    vec = FAISS.from_documents(
        docs,
        embedding=HuggingFaceEmbeddings(model_name="sentence-transformers/all-MiniLM-L6-v2"),
    )
    return vec.as_retriever(search_kwargs={"k": 2})
