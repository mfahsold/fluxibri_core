from pathlib import Path
from llm_local.retriever import builder


def test_temp_index_and_query(tmp_path, monkeypatch):
    docs_src = Path("llm_local/context_builder/documents")
    docs_dir = tmp_path / "docs"
    docs_dir.mkdir()
    for name in [
        "01_project_kickoff.txt",
        "02_energy_manager_snippet.txt",
        "03_concept_chatgpt.txt",
    ]:
        (docs_dir / name).write_text((docs_src / name).read_text(), encoding="utf-8")

    index_file = tmp_path / "index.json"
    monkeypatch.setattr(builder, "_retriever_instance", None)

    orig_rglob = Path.rglob

    def sorted_rglob(self, pattern):
        return sorted(orig_rglob(self, pattern), key=lambda p: str(p))

    monkeypatch.setattr(Path, "rglob", sorted_rglob)

    retriever = builder.get_retriever(str(docs_dir), str(index_file))
    results = retriever.search("Berlin", top_k=1)
    texts = [
        getattr(r, "text", getattr(getattr(r, "node", None), "text", str(r)))
        for r in results
    ]
    assert any("Berlin ist die Hauptstadt" in t for t in texts)
