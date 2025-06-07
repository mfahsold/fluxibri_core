import logging
from fluxibri import init_logging_and_metrics


def test_init_logging_logs_message(monkeypatch, caplog):
    monkeypatch.setattr(
        "fluxibri.orchestrator.prom_exporter.start_prometheus_exporter",
        lambda *_a, **_kw: None,
    )
    with caplog.at_level(logging.INFO):
        init_logging_and_metrics()
    assert "Logging initialized" in caplog.text


def test_setup_logging_without_yaml(monkeypatch):
    """Missing ``logging.yml`` should trigger ``basicConfig`` fallback."""
    import fluxibri.logging_config as logging_config

    root = logging.getLogger()
    for h in root.handlers[:]:
        root.removeHandler(h)

    def raise_file_not_found(*_a, **_kw):
        raise FileNotFoundError

    monkeypatch.setattr(logging_config.Path, "open", raise_file_not_found)

    logging_config.setup_logging()

    assert root.handlers
    handler = root.handlers[0]
    assert isinstance(handler, logging.StreamHandler)
    assert handler.formatter._fmt == "%(asctime)s %(levelname)-8s %(name)s: %(message)s"
