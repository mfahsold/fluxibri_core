import json
import logging
from io import BytesIO
import http.client
from unittest.mock import MagicMock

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


def test_read_http_exception(monkeypatch):
    """_read_http should return an empty dict when urlopen fails."""

    def _raise(*_a, **_kw):  # pragma: no cover - manual exception simulation
        raise RuntimeError("boom")

    monkeypatch.setattr(manager, "urlopen", _raise)
    assert manager._read_http("http://fail") == {}


def test_read_http_bad_status(monkeypatch, caplog):
    """_read_http should return empty data when HTTP status is not 200."""

    resp = MagicMock(spec=http.client.HTTPResponse)
    resp.__enter__.return_value = resp
    resp.__exit__.return_value = False
    resp.status = 404
    resp.read.return_value = b"{}"

    monkeypatch.setattr(manager, "urlopen", lambda *_a, **_kw: resp)

    with caplog.at_level(logging.WARNING, logger=manager._LOG):
        assert manager._read_http("http://bad") == {}
        assert any("status" in r.getMessage() for r in caplog.records)


def test_read_forecast_malformed(monkeypatch):
    """_read_forecast should ignore malformed JSON."""

    class BadResp(DummyResp):
        pass

    def _open(url, timeout=2):
        return BadResp(b"{ not json }")

    monkeypatch.setattr(manager, "urlopen", _open)
    assert manager._read_forecast("http://bad") == []


def test_read_forecast_logs_invalid_entries(monkeypatch, caplog):
    """Invalid forecast values should trigger a warning."""

    responses = {"http://bad": {"pv_w": [0, "foo", 1]}}
    monkeypatch.setattr(manager, "urlopen", make_dummy_open(responses))

    with caplog.at_level(logging.WARNING, logger=manager._LOG):
        result = manager._read_forecast("http://bad")

    assert result == [0.0, 1.0]
    assert any("Invalid forecast entry" in r.getMessage() for r in caplog.records)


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
