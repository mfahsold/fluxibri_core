#!/usr/bin/env python
"""
Context-Builder-Worker
• sucht relevante Dokument-Snippets (FAISS + MiniLM)
• komprimiert sie (Bullets / Triples) → fügt sie dem Prompt voran
©2025  v0.6
"""

from __future__ import annotations

import logging
import logging.config
import os
import signal
import time
from pathlib import Path
from typing import Any, Dict

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from .retriever import Retriever
from .compressor import TokenCompressor

# ────────────────────────── Logging ──────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.context")

# ─────────────────────── Channels / Consts ───────────────────
CHAN_IN   = CFG.job_channel_ctx   or "llm:jobs_ctx"
CHAN_OUT  = CFG.job_channel_small or "llm:jobs_small"
CTX_BYTES = CFG.ctx_limit_bytes   # 4096 B per default

redis  = RedisHelper(CFG.redis_url)
PROM   = init_prometheus("ctx", 9199)

# Initialisiere Retriever + Kompressor ein Mal (warm-cache)
_RETR = Retriever(top_k=CFG.retriever_top_k)
_COMP = TokenCompressor(
    max_bytes=CTX_BYTES,
    mode="triples" if CFG.context_mode == "triples" or os.getenv("TRIPLES_COMPRESSION") else "bullets",
)

# ───────────────────────── Helper-Funktionen ─────────────────
def _build_ctx(query: str) -> str:
    """Ruft Retriever → komprimiert Ergebnis in <=CTX_BYTES."""
    return _COMP.compress(_RETR.query(query))


def _handle(job: Dict[str, Any]) -> None:
    ctx = _build_ctx(job["prompt"])
    prompt = f"{ctx}\n\n{job['prompt']}" if ctx else job["prompt"]
    redis.publish(CHAN_OUT, {"id": job["id"], "prompt": prompt})
    PROM.inc()
    LOG.info("Job %s ✓ ctx=%d bytes", job["id"], len(ctx.encode()))


# ────────────────────────── Main-Loop ─────────────────────────
def main() -> None:
# Wait until Retriever signalled that the FAISS index is loaded
    while not redis.client.get("llm:ctx:index_loaded"):
        LOG.info("waiting for FAISS index …")
        time.sleep(1)
    redis.client.set("llm:worker_ctx:ready", "1", ex=300)
    LOG.info("Listening on %s", CHAN_IN)

    def _grace(*_):
        LOG.info("SIGTERM → shutdown.")
        exit(0)

    signal.signal(signal.SIGTERM, _grace)

    for msg in redis.iter_pubsub(CHAN_IN):
        try:
            _handle(msg)
        except Exception:          # robust gegen Retriever-Fehler
            LOG.exception("Unhandled exception in ctx-worker")


if __name__ == "__main__":          # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        pass
