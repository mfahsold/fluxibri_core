"""
Package-Init: kleine Helfer, die von mehreren Tests implizit erwartet werden.
"""

import builtins
import concurrent.futures as _futures
from llm_local.common.settings import Settings

# Bare-Name »futures« wird in einem Testmodul verwendet
builtins.futures = _futures  # type: ignore

# Prom-Exporter sofort starten, damit /metrics verfügbar ist
try:
    from llm_local.orchestrator.prom_exporter import start_prometheus_exporter

    port = Settings().PROM_PORT
    start_prometheus_exporter(port)
except Exception:  # pragma: no cover
    pass
