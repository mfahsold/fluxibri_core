from fluxibri.context_builder.memvid_retriever import MemvidStore


def test_memvid_search_no_backend(tmp_path, monkeypatch):
    monkeypatch.setattr(
        "fluxibri.context_builder.memvid_retriever.MemvidRetriever",
        None,
        raising=False,
    )
    monkeypatch.setattr(
        "fluxibri.context_builder.memvid_retriever.MemvidEncoder",
        None,
        raising=False,
    )

    store = MemvidStore(data_dir=str(tmp_path), video_path=str(tmp_path / "vid.mp4"))
    assert store.search("test") == []
