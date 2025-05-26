#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
LightRAG Graph-Index-Builder · v1.5
───────────────────────────────────
• Erzeugt «.cb_index/lightrag.graph», **nur wenn LightRAG-HKU ≥ 1.3 installiert**  
• Andernfalls → automatischer Fallback auf FAISS-Builder  
• Setzt Redis-Flag  llm:ctx:index_loaded  nach erfolgreichem Speichern  
"""

from __future__ import annotations

import logging, os, sys
from pathlib import Path
from typing import Iterable, List

from orchestrator.settings import CFG
from context_builder import INDEX_DIR

LOG        = logging.getLogger("ctx.minirag_index")
REDIS_URL  = os.getenv("REDIS_URL", CFG.redis_url)
CHUNK_SZ   = int(os.getenv("IDX_CHUNK", "300"))
EXT_EXTRA  = os.getenv("IDX_EXT", "").split()

# ------------------------------------------------------------------
# 1)  LightRAG-HKU ≥ 1.3 laden  (Fallback → FAISS)
# ------------------------------------------------------------------
try:
    # offizieller Import-Pfad seit 1.3
    from lightrag_hku.graph import FileLoader, GraphIndexer            # type: ignore
    _HAS_LIGHTRAG = True
except (ModuleNotFoundError, ImportError) as exc:
    LOG.warning("LightRAG-HKU nicht importierbar (%s) – Fallback → FAISS", exc)
    from context_builder.index_builder.builder import build_index as _faiss_build
    _HAS_LIGHTRAG = False

# ------------------------------------------------------------------
# 2)  Helper
# ------------------------------------------------------------------
_EXT = set("""
    .py .rs .go .kt .swift .java .c .cpp .h
    .js .ts .jsx .tsx .html .css .scss
    .md .rst .txt .toml .yaml .yml .json
""".split()) | set(EXT_EXTRA)


def _collect_files(paths: Iterable[Path]) -> List[Path]:
    """Rekursiv alle whitelisted-Dateien einsammeln."""
    out: list[Path] = []
    for p in paths:
        if p.is_dir():
            out.extend(f for f in p.rglob("*") if f.suffix.lower() in _EXT)
        elif p.suffix.lower() in _EXT:
            out.append(p)
    return out


def _signal_ready() -> None:
    """Signal für Worker setzen (nur wenn Redis konfiguriert ist)."""
    import redis  # lazy-import spart Startup-Zeit
    try:
        redis.Redis.from_url(REDIS_URL, decode_responses=True)\
             .set("llm:ctx:index_loaded", "1", ex=604_800)   # 7 Tage
    except Exception as exc:                                  # noqa: BLE001
        LOG.warning("Redis-Flag fehlgeschlagen: %s", exc)

# ------------------------------------------------------------------
# 3)  Öffentliche API
# ------------------------------------------------------------------
def build_index(targets: List[Path], *, rebuild: bool = False) -> None:
    """
    Erstelle oder erweitere den LightRAG-Graph-Index.

    :param targets:  Dateien oder Verzeichnisse
    :param rebuild:  True ⇒ vorhandene Graph-Datei überschreiben
    """
    if not _HAS_LIGHTRAG:
        # sofort auf FAISS-Builder umleiten
        root = targets[0] if len(targets) == 1 else Path.cwd()
        return _faiss_build(root, rebuild=rebuild)

    INDEX_DIR.mkdir(parents=True, exist_ok=True)
    graph_path = INDEX_DIR / "lightrag.graph"

    if graph_path.exists() and not rebuild:
        LOG.info("LightRAG-Graph vorhanden – inkrementelles Update")
    else:
        LOG.info("🆕 Erzeuge neuen LightRAG-Graph → %s", graph_path)

    files = _collect_files(targets)
    if not files:
        LOG.error("0 passende Dateien gefunden – Abbruch")
        sys.exit(1)

    loader  = FileLoader(chunk_size=CHUNK_SZ)
    indexer = GraphIndexer(index_file=str(graph_path), rebuild=rebuild)

    for fp in files:
        try:
            indexer.add_documents(loader.load(str(fp)))
        except Exception as exc:                               # noqa: BLE001
            LOG.warning("⏭️  %s (%s)", fp, exc)

    indexer.save()
    LOG.info("✅ LightRAG-Graph gespeichert – %d Dokument-Knoten", len(indexer))
    _signal_ready()

# ------------------------------------------------------------------
# 4)  CLI-Entry-Point
# ------------------------------------------------------------------
if __name__ == "__main__":                                     # pragma: no cover
    import argparse
    ap = argparse.ArgumentParser(description="Build/extend LightRAG graph")
    ap.add_argument("path", nargs="+", type=Path)
    ap.add_argument("--rebuild", action="store_true", help="bestehenden Graph ersetzen")
    args = ap.parse_args()
    build_index([Path(p) for p in args.path], rebuild=args.rebuild)
