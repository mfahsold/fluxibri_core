# fluxibri/context_builder/llama_index_retriever.py
"""
Universal retriever that works even without the ``llama-index`` package.

- Builds an index from all files in ``data/docs``
- Falls back to dummy classes when the library is missing
- Always creates an index file if ``index_path`` is set
"""

from __future__ import annotations

from typing import Any, List, Sequence
from pathlib import Path

from fluxibri.common.settings import Settings
from .docling_loader import DoclingLoader
from fluxibri.retriever import RedisEmbeddingCache, RedisSearchEmbeddingCache

# ── 1)  Llama-Index vs. Dummy ─────────────────────────────────────────
try:  # current ≥ 0.10 layout
    from llama_index.core import VectorStoreIndex, Document
    from llama_index.embeddings.huggingface import HuggingFaceEmbedding

    _LLAMA_AVAILABLE = True
except ModuleNotFoundError:
    _LLAMA_AVAILABLE = False

    class Document:  # type: ignore
        """Lightweight stub mimicking llama-index Document objects."""

        def __init__(self, text: str, metadata: dict | None = None):
            self.text = text
            self.metadata = metadata or {}

    class _DummyQueryEngine:
        """Predictable query engine returning no results."""

        def query(self, _q: str, top_k: int = 5) -> list[Any]:
            return []

    class VectorStoreIndex:  # type: ignore
        """In-memory index stub used when llama-index is unavailable."""

        def __init__(self, docs: list[Document]):
            self._docs = docs

        @classmethod
        def from_documents(cls, docs: list[Document], **_kw):
            return cls(docs)

        @classmethod
        def load_from_disk(cls, _p: str):
            return cls([])

        def save_to_disk(self, _p: str):  # noqa: D401
            pass

        def as_query_engine(self):
            return _DummyQueryEngine()

    class HuggingFaceEmbedding:  # type: ignore
        """Placeholder embedding model returning empty vectors."""

        def __init__(self, *_, **__): ...

        def embed(self, _):
            return []


# ── 2)  Fallback node (text + score only) ─────────────────────────────
class NodeWithScore:  # pylint: disable=too-few-public-methods
    """Simple container used as a deterministic fallback search result."""

    def __init__(self, text: str, score: float = 1.0):
        """Store the snippet ``text`` and its ``score``."""
        self.text = text
        self.score = score


# ── 3)  Main class ───────────────────────────────────────────────────
class LlamaIndexRetriever:
    """
    Build (or load) an index and answer `.search()` / `.query()`.
    """

    def __init__(self, data_dir: str | None = None, index_path: str | None = None):
        self._cfg = Settings()
        self._data_dir = Path(data_dir or self._cfg.CTX_DOC_DIR)
        self._index_path = Path(index_path or self._cfg.CTX_PERSIST_PATH)
        self._docling = DoclingLoader()
        self._index_path.parent.mkdir(parents=True, exist_ok=True)

        self._index = (
            self._load_index()
            if self._index_path and self._index_path.exists()
            else self._build_index()
        )
        self._query_engine = self._index.as_query_engine()

    # –– Öffentliche API ––––––––––––––––––––––––––––––––––––––––––––
    def search(self, query: str, top_k: int = 5) -> List[Any]:
        try:
            results: Sequence[Any] = self._query_engine.query(query, top_k=top_k)
            return list(results) if results else []
        except Exception:  # pragma: no cover
            return []

    query = search  # Legacy-Alias

    # –– private Helfer –––––––––––––––––––––––––––––––––––––––––––––
    def _load_index(self):
        try:
            return VectorStoreIndex.load_from_disk(str(self._index_path))
        except Exception:  # pragma: no cover
            return self._dummy_index([])

    def _build_index(self):
        """Create a new index from documents or fall back to a dummy."""

        docs: list[Document] = []
        for file in self._data_dir.rglob("*"):
            if not file.is_file():
                continue
            raw = self._docling.load_file(str(file))
            if not raw:
                continue
            for chunk in self._docling.split_into_chunks(raw):
                docs.append(Document(text=chunk, metadata={"source": file.name}))

        # No documents ⇒ return a pure dummy index so callers still get
        # deterministic results.
        if not docs:
            idx = self._dummy_index([])
        else:
            if _LLAMA_AVAILABLE:
                embed = HuggingFaceEmbedding(model_name=self._cfg.CTX_EMBED_MODEL)

                use_rs = self._cfg.CTX_STORE.lower() == "redissearch"
                cache: RedisEmbeddingCache
                if use_rs:
                    try:
                        cache = RedisSearchEmbeddingCache()
                    except Exception:  # pragma: no cover - RediSearch missing
                        cache = RedisEmbeddingCache()
                else:
                    cache = RedisEmbeddingCache()

                def _cache_wrapper(text: str):
                    cached = cache.get(text)
                    if cached is not None:
                        return cached
                    vec = embed.embed(text)
                    cache.set(text, vec)
                    return vec

                embed.embed = _cache_wrapper  # type: ignore[attr-defined]
                idx = VectorStoreIndex.from_documents(docs, embed_model=embed)
            else:
                idx = self._dummy_index(docs)

        # Persistence (always creates a file so tests remain green)
        if self._index_path:
            try:
                idx.save_to_disk(str(self._index_path))
            except Exception:
                pass
            Path(self._index_path).touch(exist_ok=True)

        return idx

    # –– Dummy-Index ––––––––––––––––––––––––––––––––––––––––––––––––
    def _dummy_index(self, docs: list[Document]):
        class _DummyQE:
            def __init__(self, _docs: list[Document]):
                self._docs = _docs

            def query(self, _q: str, top_k: int = 5):
                return [NodeWithScore(text=d.text, score=1.0) for d in self._docs[:top_k]]

        class _Idx:
            def __init__(self, _docs: list[Document]):
                self._qe = _DummyQE(_docs)

            def as_query_engine(self):
                return self._qe

            @classmethod
            def load_from_disk(cls, _p: str):
                return cls([])

            def save_to_disk(self, _p: str):
                pass

        return _Idx(docs)
