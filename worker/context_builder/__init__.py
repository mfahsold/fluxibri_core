# SPDX-License-Identifier: MIT
"""Context-Builder package initialisation.

Stellt eine einzige öffentliche Convenience-Funktion bereit:

    build_context(prompt: str) -> str
"""

from pathlib import Path

# Projekt-Root (…/llama_local)
ROOT = Path(__file__).resolve().parents[2]

# Ordner für FAISS-Index & Metadaten
INDEX_DIR = ROOT / ".cb_index"
INDEX_DIR.mkdir(parents=True, exist_ok=True)

def build_context(prompt: str) -> str:          # lazy-import vermeidet Zirkelschleife
    from .pipeline import build_context as _build  # import erst **nach** INDEX_DIR-Def.
    return _build(prompt)

__all__ = ["build_context", "INDEX_DIR"]
