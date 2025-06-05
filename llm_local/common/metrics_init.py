"""Helper to start the Prometheus exporter when needed."""
from __future__ import annotations

from llm_local.common.settings import Settings


def init_metrics() -> None:
    """Start the exporter on the configured port if possible."""
    try:
        from llm_local.orchestrator.prom_exporter import start_prometheus_exporter

        start_prometheus_exporter(Settings().PROM_PORT)
    except Exception:
        pass

__all__ = ["init_metrics"]
