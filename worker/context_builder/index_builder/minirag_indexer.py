"""
MiniRAG Graph-Index builder  ░░ v1.0
Builds/extends a LightRAG graph index in ‹.cb_index› and
signals readiness via Redis key  «llm:ctx:index_loaded».
"""

from __future__ import annotations
import logging, os, argparse
from pathlib import Path
from typing import List
import redis
from orchestrator.settings import CFG
from context_builder import INDEX_DIR
from lightrag.index import GraphIndexer, FileLoader      # ← MiniRAG SDK

LOG = logging.getLogger("ctx.minirag_index")
REDIS_URL = os.getenv("REDIS_URL", CFG.redis_url)

def build_index(paths: List[Path], rebuild: bool = False) -> None:
    INDEX_DIR.mkdir(exist_ok=True, parents=True)
    idx_path = INDEX_DIR / "lightrag.graph"
    loader   = FileLoader(ignore_globs=["venv/**","**/__pycache__/**",".git/**"])
    indexer  = GraphIndexer(index_file=str(idx_path), rebuild=rebuild)
    for p in paths:
        indexer.add_documents(loader.load(str(p)))
    indexer.save()

    # readiness flag
    try:
        redis.Redis.from_url(REDIS_URL, decode_responses=True)\
             .set("llm:ctx:index_loaded", "1")
    except Exception as exc:
        LOG.warning("Redis flag failed: %s", exc)
    LOG.info("✅  MiniRAG graph index at %s (%d docs)", idx_path, len(indexer))

if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("root", type=Path, help="file or directory")
    ap.add_argument("--rebuild", action="store_true")
    args = ap.parse_args()
    targets = [args.root] if args.root.is_file() else list(args.root.rglob("*"))
    build_index(targets, args.rebuild)
