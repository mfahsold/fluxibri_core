from hypothesis import given, strategies as st, settings, HealthCheck

from llm_local.orchestrator.core import generate_response


class DummyRetriever:
    def __init__(self, docs):
        self._docs = docs

    def search(self, *_, **__):
        class Doc:
            def __init__(self, text):
                self.text = text

        return [Doc(d) for d in self._docs]


@given(
    snippets=st.lists(st.text(min_size=1, max_size=50), max_size=20),
    question=st.text(min_size=1, max_size=200),
)
@settings(deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
def test_prompt_properties(monkeypatch, snippets, question):
    dummy = DummyRetriever(snippets)
    monkeypatch.setattr(
        "llm_local.retriever.builder.get_retriever",
        lambda: dummy,
    )
    monkeypatch.setattr(
        "llm_local.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    monkeypatch.setattr(
        "llm_local.retriever.builder._retriever_instance",
        None,
        raising=False,
    )

    result = generate_response(question)

    for snippet in snippets:
        clean_snip = snippet.replace("{", "").replace("}", "").strip()
        assert clean_snip in result
    assert question.replace("{", "").replace("}", "") in result
    assert "{" not in result and "}" not in result
    assert len(result.split()) < 32000
