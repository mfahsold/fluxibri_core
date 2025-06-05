from __future__ import annotations

import logging
import logging.config
import sys
from pathlib import Path

import yaml

from llm_local.orchestrator.prom_exporter import start_prometheus_exporter
from llm_local.common.settings import Settings


def setup_logging() -> None:
    """Load logging.yml and configure the standard library logger."""
    config_file = Path(__file__).resolve().parent.parent / "logging.yml"
    try:
        with config_file.open("r", encoding="utf-8") as fh:
            config = yaml.safe_load(fh)
        (config_file.parent / "logs").mkdir(exist_ok=True)
        logging.config.dictConfig(config)
    except Exception:
        # Fallback used when YAML is missing or invalid
        logging.basicConfig(
            level=logging.INFO,
            format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
            stream=sys.stdout,
        )


def init_metrics(port: int | None = None) -> None:
    """Start the Prometheus exporter if possible."""
    actual_port = port or Settings().PROM_PORT
    try:
        start_prometheus_exporter(actual_port)
    except Exception:
        pass


__all__ = ["setup_logging", "init_metrics"]
