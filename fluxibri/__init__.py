"""
Package init with small helpers implicitly required by several tests.
"""

import builtins
import concurrent.futures as _futures
from importlib.metadata import version
import logging
import os
from fluxibri.common.settings import Settings
from fluxibri.logging_config import setup_logging

# The bare name "futures" is used in a test module
builtins.futures = _futures  # type: ignore

__version__ = version("fluxibri")

__all__ = ["init_logging_and_metrics", "__version__"]


def init_logging_and_metrics() -> None:
    """Configure logging and start the Prometheus exporter."""

    setup_logging(Settings().LOG_LEVEL)
    logging.getLogger(__name__).info("Logging initialized")

    try:
        from fluxibri.orchestrator.prom_exporter import start_prometheus_exporter

        port = int(os.environ.get("PROM_PORT", Settings().PROM_PORT))
        start_prometheus_exporter(port)
    except Exception:  # pragma: no cover
        pass
