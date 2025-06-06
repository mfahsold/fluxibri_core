import json
from io import BytesIO

from fluxibri.energy import manager


class DummyResp(BytesIO):
    def __enter__(self):
        return self

    def __exit__(self, *exc):
        pass


def make_dummy_open(data_by_url):
    def _open(url, timeout=2):
        data = data_by_url.get(url, {})
        return DummyResp(json.dumps(data).encode())

    return _open


def test_get_energy_status_performance(monkeypatch):
    monkeypatch.setenv("ENERGY_ENDPOINT", "http://localhost/api")
    dummy_open = make_dummy_open({"http://localhost/api": {"battery_soc": 80, "pv_w": 250}})
    monkeypatch.setattr(manager, "urlopen", dummy_open)
    assert manager.get_energy_status() == "performance"


def test_get_energy_status_forecast_performance(monkeypatch):
    responses = {
        "http://localhost/api": {"battery_soc": 80, "pv_w": 10},
        "http://localhost/forecast": {"pv_w": [0, 300, 0]},
    }
    monkeypatch.setenv("ENERGY_ENDPOINT", "http://localhost/api")
    monkeypatch.setenv("ENG_PV_FORECAST_URL", "http://localhost/forecast")
    monkeypatch.setattr(manager, "urlopen", make_dummy_open(responses))
    assert manager.get_energy_status() == "performance"


def test_get_energy_status_forecast_balanced(monkeypatch):
    responses = {
        "http://localhost/api": {"battery_soc": 50, "pv_w": 10},
        "http://localhost/forecast": {"pv_w": [50, 40, 20]},
    }
    monkeypatch.setenv("ENERGY_ENDPOINT", "http://localhost/api")
    monkeypatch.setenv("ENG_PV_FORECAST_URL", "http://localhost/forecast")
    monkeypatch.setattr(manager, "urlopen", make_dummy_open(responses))
    assert manager.get_energy_status() == "balanced"
