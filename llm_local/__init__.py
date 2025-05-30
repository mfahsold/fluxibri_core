"""
Root-Package *llm_local* – nur Basiselemente.
"""

from importlib import import_module as _imp
import sys as _sys

__version__ = "0.1.0"  # Banner, wird später vom Git-Hash ergänzt

# ── Proto-Alias ───────────────────────────────────────────────────────
try:
    _pb2 = _imp("llm_local_pb2")                         # Stub oder Codegen
    _sys.modules[__name__ + ".llm_local_pb2"] = _pb2
    setattr(_sys.modules[__name__], "llm_local_pb2", _pb2)
except ModuleNotFoundError:
    # proto noch nicht gebaut – Tests, die ihn brauchen, werden daran erinnern
    pass
