import context_builder as cb
import pytest

@pytest.mark.parametrize("k", [1, 2, 3])
def test_retriever_returns_k_results(k):
    r = cb.Retriever(top_k=k)
    res = r.query("unit test")
    assert len(res) == k
    assert all("echo" in x for x in res)
