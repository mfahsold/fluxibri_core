"""
Bridge-Namespace  ``worker``  →  ``llm_local.workers``

• Spiegelt öffentliche Symbole des echten ``llm_local.workers``-Pakets
• Baut einen stabilen Suchpfad, egal ob ``__file__`` oder
  ``__spec__.origin`` verfügbar ist.
"""

from importlib import import_module as _imp
import importlib.util as _util
import os as _os
import sys as _sys
from types import ModuleType as _ModuleType

# ─────────────────────────────────────────────────────────────────────────────
# 1) Echte Implementierungen importieren und spiegeln
# ─────────────────────────────────────────────────────────────────────────────
_real = _imp("llm_local.workers")
globals().update(_real.__dict__)

# ─────────────────────────────────────────────────────────────────────────────
# 2) Alias-Verzeichnis zuverlässig ermitteln
# ─────────────────────────────────────────────────────────────────────────────
_alias_dir: str | None = None

# (a) reguliere Pakete → __file__ vorhanden
if "__file__" in globals() and globals()["__file__"]:
    _alias_dir = _os.path.dirname(globals()["__file__"])

# (b) namespace-package ohne __file__, aber origin vorhanden
elif (spec := globals().get("__spec__")) and getattr(spec, "origin", None):
    _alias_dir = _os.path.dirname(spec.origin)

# (c) Fallback: suche im aktuellen Arbeitsverzeichnis
if not _alias_dir:
    _cwd_candidate = _os.path.join(_os.getcwd(), "worker")
    _alias_dir = _cwd_candidate if _os.path.isdir(_cwd_candidate) else ""

# ─────────────────────────────────────────────────────────────────────────────
# 3) Suchpfad kombinieren (Alias + Original)
# ─────────────────────────────────────────────────────────────────────────────
__path__ = ([_alias_dir] if _alias_dir else []) + list(_real.__path__)  # type: ignore[assignment]

# Keine Vorab-Imports, um negativen Import-Cache zu vermeiden!
