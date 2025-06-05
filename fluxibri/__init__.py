"""
Package-Init: kleine Helfer, die von mehreren Tests implizit erwartet werden.
"""

import builtins
import concurrent.futures as _futures
import logging
import os
import sys

sys.modules.setdefault("llm_local", sys.modules[__name__])
from fluxibri.common.settings import Settings
from fluxibri.logging_config import setup_logging

# Bare-Name »futures« wird in einem Testmodul verwendet
builtins.futures = _futures  # type: ignore

__all__ = ["init_logging_and_metrics"]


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
