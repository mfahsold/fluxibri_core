# SPDX-License-Identifier: MIT
"""
Context-Builder package initialisation.

Öffentliche Convenience-Funktion
    build_context(prompt: str) -> str
"""
from importlib.metadata import version
from pathlib import Path

# Projekt-Root (…/llm_local)
ROOT = Path(__file__).resolve().parents[2]

# Ordner für FAISS-/MiniRAG-Index & Metadaten
INDEX_DIR = ROOT / ".cb_index"
INDEX_DIR.mkdir(parents=True, exist_ok=True)

def build_context(prompt: str) -> str:          # Lazy-Import vermeidet Zirkelschleife
    from .pipeline import build_context as _b   # Import erst **nach** INDEX_DIR-Def.
    return _b(prompt)

__all__ = ["build_context", "INDEX_DIR", "__version__"]
__version__ = version("llm_local")
