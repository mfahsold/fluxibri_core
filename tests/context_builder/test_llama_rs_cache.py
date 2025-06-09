import types
from pathlib import Path

import fluxibri.context_builder.llama_index_retriever as lir


def test_uses_redissearch_cache(monkeypatch, tmp_path):
    monkeypatch.setenv("CTX_STORE", "redissearch")
    monkeypatch.setattr(lir, "_LLAMA_AVAILABLE", True)

    class DummyDocling:
        def load_file(self, _p):
            return "foo"

        def split_into_chunks(self, text):
            return [text]

    monkeypatch.setattr(lir, "DoclingLoader", lambda: DummyDocling())

    class DummyEmbed:
        def embed(self, _t):
            return [0.1]

    monkeypatch.setattr(lir, "HuggingFaceEmbedding", lambda *a, **kw: DummyEmbed())

    init_calls = {}

    class DummyCache:
        def __init__(self, *a, **kw):
            init_calls["redissearch"] = True

        def get(self, _):
            return None

        def set(self, *_):
            pass

    monkeypatch.setattr(lir, "RedisSearchEmbeddingCache", DummyCache)
    monkeypatch.setattr(lir, "RedisEmbeddingCache", DummyCache)

    class DummyIndex:
        def __init__(self, docs, **_kw):
            pass

        @classmethod
        def from_documents(cls, docs, embed_model=None):
            return cls(docs)

        @classmethod
        def load_from_disk(cls, path):
            return cls([])

        def save_to_disk(self, path):
            pass

        def as_query_engine(self):
            class QE:
                def query(self, _q, top_k=5):
                    return []

            return QE()

    monkeypatch.setattr(lir, "VectorStoreIndex", DummyIndex)
    monkeypatch.setattr(
        lir,
        "Document",
        lambda text, metadata=None: types.SimpleNamespace(text=text, metadata=metadata or {}),
    )

    docs_dir = tmp_path / "docs"
    docs_dir.mkdir()
    (docs_dir / "a.txt").write_text("dummy")

    lir.LlamaIndexRetriever(str(docs_dir), str(tmp_path / "idx.json"))
    assert init_calls.get("redissearch")
