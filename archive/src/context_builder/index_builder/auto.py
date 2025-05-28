#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Auto-Indexer · v2.1
────────────────────────────────────────────────────────────
Strategie
─────────
1. Existiert ein LightRAG-Graph? → nichts zu tun.
2. Wenn lightrag_hku **installiert** ⇒ baue/aktualisiere Graph.
3. Andernfalls:
   • Linux    mit scann-wheels ⇒ FAISS-Index (ScaNN-kompatible Modi)
   • macOS / andere Plattformen ⇒ klassischer FAISS-HNSW-Index

Programmatic Use:
    build_index_auto([Path("src")], rebuild=False)

CLI-Shortcut:
    python -m context_builder.index_builder.auto <paths> [--rebuild]
"""
from __future__ import annotations

import argparse
import importlib
import logging
import platform
import sys
from pathlib import Path
from typing import List

from orchestrator.settings import CFG

# 1️⃣  LightRAG-Graph-Builder  (optional)
from context_builder.index_builder.minirag_indexer import (  # behalten für BW-Kompat
    build_index as _lrag_build,
)

# 2️⃣  FAISS-/ScaNN-Builder
from context_builder.index_builder.builder import (
    build_index as _faiss_build,
)

LOG = logging.getLogger("ctx.index_builder.auto")


def _has_module(name: str) -> bool:
    """True ⇢ Modul kann importiert werden, ohne es dauerhaft zu laden."""
    try:
        importlib.import_module(name)
        return True
    except ModuleNotFoundError:
        return False


# ───────────────────────── PUBLIC API ─────────────────────────
def build_index_auto(paths: List[Path], *, rebuild: bool = False) -> None:
    """
    Auto-Erkennung des bestmöglichen Back-Ends und Index-Build auslösen.
    """
    index_root = paths[0] if len(paths) == 1 else Path.cwd()

    # — (A) Bereits vorhandener Graph —
    if (Path(CFG.context_index_dir) / "lightrag.graph").exists():
        LOG.info("LightRAG-Graph vorhanden – Index-Build übersprungen")
        return

    # — (B) LightRAG-SDK installiert? —
    if _has_module("lightrag_hku"):
        LOG.info("LightRAG-SDK gefunden – baue/aktualisiere Graph")
        _lrag_build(paths, rebuild=rebuild)
        return

    # — (C) ScaNN (nur Linux) —
    if platform.system() == "Linux" and _has_module("scann"):
        LOG.info("ScaNN-kompatibler FAISS-Index wird erzeugt")
        _faiss_build(index_root, rebuild=rebuild)
        return

    # — (D) Standard-FAISS-HNSW —
    LOG.info("Kein LightRAG / ScaNN – verwende FAISS-HNSW")
    _faiss_build(index_root, rebuild=rebuild)


# ─────────────────────── Convenience-CLI ───────────────────────
if __name__ == "__main__":  # pragma: no cover
    ap = argparse.ArgumentParser(
        description="Auto-Indexer LightRAG ⇢ FAISS",
        formatter_class=argparse.ArgumentDefaultsHelpFormatter,
    )
    ap.add_argument(
        "path",
        nargs="+",
        type=Path,
        help="Dateien oder Verzeichnisse, die indiziert werden sollen",
    )
    ap.add_argument(
        "--rebuild",
        action="store_true",
        help="Index komplett neu erzeugen (statt anhängen)",
    )
    opts = ap.parse_args()
    build_index_auto(opts.path, rebuild=opts.rebuild)
    sys.exit(0)
