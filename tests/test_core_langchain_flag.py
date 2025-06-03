# tests/test_core_langchain_flag.py

import pytest
from llm_local.orchestrator.core import generate_response


class DummyLCQA:
    """Simuliert eine LangChain Retrieval-QA-Chain."""

    def __call__(self, inputs):
        # inputs kommt als {"query": "..."}
        query = inputs.get("query") if isinstance(inputs, dict) else str(inputs)
        return {"result": f"LC-ANSWER for '{query}'"}


@pytest.fixture(autouse=True)
def patch_langchain(monkeypatch):
    """
    Patcht alle LangChain-Abhängigkeiten, sodass kein echtes Modell
    oder echter FAISS-Index geladen wird.
    """
    # RetrievalQA.from_chain_type(...) → DummyLCQA()
    monkeypatch.setattr(
        "llm_local.orchestrator.core.RetrievalQA",
        type(
            "X",
            (),
            {"from_chain_type": classmethod(lambda cls, **kwargs: DummyLCQA())},
        ),
    )

    # HuggingFacePipeline.from_model_id(...) → Dummy-Objekt
    monkeypatch.setattr(
        "llm_local.orchestrator.core.HuggingFacePipeline",
        type("P", (), {"from_model_id": classmethod(lambda cls, *a, **kw: object())}),
    )

    # FAISS.from_documents(...) → DummyVec mit as_retriever()
    class _DummyVec:
        def as_retriever(self):
            return None

    monkeypatch.setattr(
        "llm_local.orchestrator.core.FAISS",
        type("F", (), {"from_documents": classmethod(lambda cls, *a, **kw: _DummyVec())}),
    )

    # HuggingFaceEmbeddings(...) → None
    monkeypatch.setattr(
        "llm_local.orchestrator.core.HuggingFaceEmbeddings",
        lambda *a, **kw: None,
    )


def test_generate_response_langchain_path():
    """
    Wenn use_langchain=True gesetzt ist, muss generate_response()
    den DummyLCQA nutzen und dessen Ergebnis zurückliefern.
    """
    prompt = "Wie groß ist der Mond?"
    resp = generate_response(prompt, use_big_model=False, use_langchain=True)
    assert resp == "LC-ANSWER for 'Wie groß ist der Mond?'"
