from fluxibri.context_builder.hybrid_retriever import HybridRetriever


def test_calls_both_backends(monkeypatch):
    calls = {}

    class DummyLlama:
        def __init__(self, *_a, **_kw):
            calls['llama_init'] = True
        def search(self, *_a, **_kw):
            calls['llama'] = True
            return ['llama']

    class DummyMemvid:
        def __init__(self, *_a, **_kw):
            calls['memvid_init'] = True
        def search(self, *_a, **_kw):
            calls['memvid'] = True
            return ['memvid']

    monkeypatch.setattr('fluxibri.context_builder.hybrid_retriever.LlamaIndexRetriever', DummyLlama)
    monkeypatch.setattr('fluxibri.context_builder.hybrid_retriever.MemvidStore', DummyMemvid)

    retriever = HybridRetriever('docs', 'index')
    results = retriever.search('hi', top_k=1)
    assert results == (['llama'], ['memvid'])
    assert 'llama' in calls and 'memvid' in calls


def test_memvid_missing(monkeypatch):
    class DummyLlama:
        def search(self, *_a, **_kw):
            return ['llama']
    monkeypatch.setattr('fluxibri.context_builder.hybrid_retriever.LlamaIndexRetriever', DummyLlama)
    monkeypatch.setattr('fluxibri.context_builder.hybrid_retriever.MemvidStore', None)

    retriever = HybridRetriever('docs', 'index')
    results = retriever.search('hi', top_k=1)
    assert results == (['llama'], [])
