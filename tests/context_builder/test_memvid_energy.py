from fluxibri.context_builder.memvid_retriever import MemvidStore
import fluxibri.energy.manager as energy_manager


def test_memvid_build_on_performance(monkeypatch, tmp_path):
    # Force performance mode
    monkeypatch.setattr(energy_manager, "get_energy_status", lambda: "performance")

    calls = []

    def fake_build(self):
        calls.append(True)

    monkeypatch.setattr(MemvidStore, "_build_index", fake_build, raising=False)

    class DummyRetriever:
        def __init__(self, *a, **kw):
            pass

        def search(self, *a, **kw):
            return []

    monkeypatch.setattr(
        "fluxibri.context_builder.memvid_retriever.MemvidRetriever",
        DummyRetriever,
        raising=False,
    )

    data_dir = tmp_path / "docs"
    data_dir.mkdir()

    store = MemvidStore(str(data_dir), str(tmp_path / "vid.mp4"))
    store.search("foo")

    assert calls, "_build_index not called in performance mode"
