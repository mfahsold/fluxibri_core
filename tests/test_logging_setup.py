import logging
from pathlib import Path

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


def test_log_files_and_orchestrator_message(monkeypatch):
    """Initialize logging and ensure files exist and store messages."""
    monkeypatch.setattr(
        "fluxibri.orchestrator.prom_exporter.start_prometheus_exporter",
        lambda *_a, **_kw: None,
    )

    app_log = Path("logs/app.log")
    worker_log = Path("logs/worker_small.log")

    for log_file in (app_log, worker_log):
        if log_file.exists():
            log_file.unlink()

    init_logging_and_metrics()

    assert app_log.exists()
    assert worker_log.exists()

    logger = logging.getLogger("orchestrator")
    message = "orchestrator message"
    logger.info(message)

    for handler in logger.handlers:
        try:
            handler.flush()
        except Exception:
            pass

    assert message in app_log.read_text(encoding="utf-8")
