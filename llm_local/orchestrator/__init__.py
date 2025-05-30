"""
Bridge-Namespace – leitet alles auf `llm_local.orchestrator` um,
damit Fremdcode mit `import orchestrator.*` läuft.
"""
from importlib import import_module as _imp
import sys as _sys

_real = _imp("llm_local.orchestrator")
globals().update(_real.__dict__)       # exportiert core, grpc_server, ...

# Settings explizit sichtbar machen
from .settings import Settings         # noqa: E402
__all__ = ["Settings"] + [k for k in _real.__dict__ if not k.startswith("_")]
