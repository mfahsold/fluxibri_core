from llm_local.retriever.builder import get_retriever

def test_retriever_search_empty(monkeypatch, tmp_path):
    # Doc-Verzeichnis leeren oder auf ungültiges pfad setzen
    monkeypatch.setenv("FAISS_INDEX_PATH", str(tmp_path / "nix"))
    monkeypatch.setenv("DOC_INDEX_PATH", str(tmp_path / "nix.pkl"))
    retriever = get_retriever()  # Instanziert LlamaIndexBuilder
    # LlamaIndexBuilder.query() sollte [] zurückgeben, falls Index nicht (korrekt) aufgebaut
    results = retriever.query("irgendeine Frage", top_k=3)
    assert isinstance(results, list)
    assert results == []
