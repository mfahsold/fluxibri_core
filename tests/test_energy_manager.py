import json
from io import BytesIO

from llm_local.energy import manager


class DummyResp(BytesIO):
    def __enter__(self):
        return self

    def __exit__(self, *exc):
        pass


def dummy_open(_url, timeout=2):
    data = {"battery_soc": 80, "pv_w": 250}
    return DummyResp(json.dumps(data).encode())


def test_get_energy_status_performance(monkeypatch):
    monkeypatch.setenv("ENERGY_ENDPOINT", "http://localhost/api")
    monkeypatch.setattr(manager, "urlopen", dummy_open)
    assert manager.get_energy_status() == "performance"
