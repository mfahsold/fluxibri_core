from pathlib import Path

import pytest

from fluxibri.retriever import builder


class DummyRanker:
    def __init__(self, *args, **kwargs):
        pass

    def predict(self, pairs):
        # invert order: second doc should score higher
        return [0.1 * i for i in range(len(pairs))][::-1]


@pytest.fixture()
def corpus_dir():
    return Path(__file__).parent / "corpus"


def test_reranking_sorts_results(monkeypatch, tmp_path, corpus_dir):
    monkeypatch.setattr(builder, "_retriever_instance", None, raising=False)
    monkeypatch.setattr(builder, "CrossEncoder", DummyRanker)
    # ensure dummy index to avoid heavy deps
    monkeypatch.setattr("fluxibri.context_builder.llama_index_retriever._LLAMA_AVAILABLE", False)

    retriever = builder.get_retriever(str(corpus_dir), str(tmp_path / "idx.json"))
    results = retriever.search("q", top_k=2)
    assert [r.text for r in results] == ["second document", "first document"]
