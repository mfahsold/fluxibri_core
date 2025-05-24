"""
Auto-Indexer ░░ MiniRAG → FAISS Fallback
Aufruf:  build_index_auto(target_paths: list[Path], rebuild=False)
"""

from __future__ import annotations
import logging
from pathlib import Path
from typing import List

from context_builder import INDEX_DIR
from context_builder.index_builder.minirag_indexer import build_index as _mr_build
from context_builder.index_builder.builder        import build_index as _faiss_build

LOG = logging.getLogger("ctx.index_builder.auto")

def build_index_auto(targets: List[Path], *, rebuild: bool = False) -> None:
    """
    1️⃣ Wenn MiniRAG installiert  **und**   lightrag.graph nicht aktuell → baue Graph  
    2️⃣ Sonst fallback auf FAISS-Index.
    """
    try:
        import minirag_hku                         # noqa: F401
        LOG.info("MiniRAG-SDK gefunden – versuche Graph-Build")
        _mr_build(targets, rebuild=rebuild)
        return
    except Exception as exc:                       # noqa: BLE001
        LOG.warning("MiniRAG nicht verfügbar (%s) – FAISS-Fallback", exc)

    root = targets[0] if len(targets) == 1 else Path.cwd()
    _faiss_build(root, rebuild=rebuild)

# Convenience-CLI ------------------------------------------------------
if __name__ == "__main__":                         # pragma: no cover
    import argparse, sys
    ap = argparse.ArgumentParser(description="Auto-Indexer MiniRAG ⇢ FAISS")
    ap.add_argument("path", nargs="+", type=Path, help="Dateien oder Verzeichnisse")
    ap.add_argument("--rebuild", action="store_true")
    args = ap.parse_args()
    build_index_auto(args.path, rebuild=args.rebuild)
    sys.exit(0)
