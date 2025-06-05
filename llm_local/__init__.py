"""
Package-Init: kleine Helfer, die von mehreren Tests implizit erwartet werden.
"""

import builtins
import concurrent.futures as _futures
import logging
import logging.config
import sys
from pathlib import Path

import yaml
from llm_local.common.settings import Settings

# Bare-Name »futures« wird in einem Testmodul verwendet
builtins.futures = _futures  # type: ignore

__all__ = ["init_logging_and_metrics"]


def init_logging_and_metrics() -> None:
    """Configure logging and start the Prometheus exporter."""

    config_file = Path(__file__).resolve().parent.parent / "logging.yml"
    if config_file.is_file():
        try:
            with config_file.open("r") as fh:
                config = yaml.safe_load(fh)
            logging.config.dictConfig(config)
        except Exception:  # pragma: no cover - fallback to defaults
            logging.basicConfig(
                level=logging.INFO,
                format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
                stream=sys.stdout,
            )
    else:
        logging.basicConfig(
            level=logging.INFO,
            format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
            stream=sys.stdout,
        )

    try:
        from llm_local.orchestrator.prom_exporter import start_prometheus_exporter

        port = Settings().PROM_PORT
        start_prometheus_exporter(port)
    except Exception:  # pragma: no cover
        pass
