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


def test_memvid_build_on_init(tmp_path, monkeypatch):
    calls = []

    class DummyEncoder:
        def __init__(self):
            calls.append("enc_init")

        def add_chunks(self, chunks):
            calls.append(f"add_{len(chunks)}")

        def build_video(self, video, meta):
            calls.append("build_video")

    class DummyRetriever:
        def __init__(self, *a, **kw):
            calls.append("retriever_init")

        def search(self, *a, **kw):
            return []

    monkeypatch.setattr(
        "fluxibri.context_builder.memvid_retriever.MemvidEncoder",
        DummyEncoder,
        raising=False,
    )
    monkeypatch.setattr(
        "fluxibri.context_builder.memvid_retriever.MemvidRetriever",
        DummyRetriever,
        raising=False,
    )

    data_dir = tmp_path / "docs"
    data_dir.mkdir()
    (data_dir / "file.txt").write_text("hello")

    store = MemvidStore(data_dir=str(data_dir), video_path=str(tmp_path / "vid.mp4"))

    assert "enc_init" in calls, "_build_index not triggered"
    assert "retriever_init" in calls, "retriever was not initialized"
    assert store._retriever is not None
