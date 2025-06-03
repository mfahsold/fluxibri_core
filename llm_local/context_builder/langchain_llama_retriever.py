# llm_local/context_builder/langchain_llama_retriever.py
"""
LangChain-kompatibler Retriever, der **auch ohne installierte LangChain**
oder FAISS fehlerfrei initialisiert.  
Die Unit-Tests monkeypatchen die Symbole `FAISS`, `HuggingFaceEmbeddings`
direkt auf diesem Modul; deshalb existieren hier Dummy-Klassen, falls der
Import fehlschlägt.
"""

from __future__ import annotations

from pathlib import Path
from typing import Any, List

# ––– Soft-Import LangChain-Komponenten –––––––––––––––––––––––––––––––
try:
    from langchain.vectorstores import FAISS  # type: ignore
    from langchain.embeddings import HuggingFaceEmbeddings  # type: ignore

    _LC_OK = True
except Exception:  # pragma: no cover  – keine LangChain-Installation
    _LC_OK = False

    class FAISS:  # type: ignore
        """Minimaler Platzhalter – wird in den Tests überschrieben."""
        @classmethod
        def from_documents(cls, *a, **kw):  # noqa: D401
            return cls()

        def as_retriever(self, **_kw):
            return None

    class HuggingFaceEmbeddings:  # type: ignore
        def __init__(self, *_, **__): ...
        def embed_documents(self, *_a, **_kw): return []

# ––– Fabrik-Funktion ––––––––––––––––––––––––––––––––––––––––––––––
def get_langchain_retriever() -> Any:  # noqa: D401
    """
    Gibt ein Objekt zurück, das von
    `llm_local.orchestrator.core.generate_response(..., use_langchain=True)`
    als Retriever verwendet wird.

    * Ohne LangChain-Installationen → `None` (Dummy),
      die Tests patchen anschließend `FAISS.as_retriever`.
    * Mit LangChain → richtiger Retriever über Mini-Dummy-Dokumente.
    """
    if not _LC_OK:
        return None  # Dummy – Tests übernehmen das Patching

    # Minimales Dokument-Stub (reicht LangChain zum Initialisieren)
    docs: List[Any] = [{"page_content": "dummy"}]

    vec = FAISS.from_documents(
        docs,
        embedding=HuggingFaceEmbeddings(
            model_name="sentence-transformers/all-MiniLM-L6-v2"
        ),
    )
    return vec.as_retriever(search_kwargs={"k": 2})
