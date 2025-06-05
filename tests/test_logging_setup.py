import logging
from llm_local import init_logging_and_metrics


def test_init_logging_logs_message(monkeypatch, caplog):
    monkeypatch.setattr(
        "llm_local.orchestrator.prom_exporter.start_prometheus_exporter",
        lambda *_a, **_kw: None,
    )
    with caplog.at_level(logging.INFO):
        init_logging_and_metrics()
    assert "Logging initialized" in caplog.text
