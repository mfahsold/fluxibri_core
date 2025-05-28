from context_builder.retriever import Retriever
import pytest

@pytest.mark.timeout(10)
def test_retriever_responds():
    r = Retriever(top_k=3)
    ctx = r.query("Hello World")
    assert isinstance(ctx, list) and ctx, "Keine Treffer"
    assert all(isinstance(t, str) for t in ctx)
