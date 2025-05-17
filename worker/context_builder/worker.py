#!/usr/bin/env python
"""
Context-Builder-Worker v0.5
• holt Top-K-Snippets via FAISS/MiniLM
• komprimiert (Bullets | Triples) → prep. prompt
"""
from __future__ import annotations

import logging, logging.config, os, signal
from pathlib import Path
from typing import Any, Dict

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.settings   import CFG
from worker.prom_metrics     import init_prometheus
from .retriever              import Retriever
from .compressor             import TokenCompressor

# ── Logging ─────────────────────────────────────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.context")

# ── Channels / Consts ──────────────────────────────────────────────
CHAN_IN   = CFG.job_channel_ctx   or "llm:jobs_ctx"
CHAN_OUT  = CFG.job_channel_small or "llm:jobs_small"
CTX_BYTES = 4096

redis  = RedisHelper(CFG.redis_url)
PROM   = init_prometheus("ctx", 9199)

_RETR = Retriever(top_k=CFG.retriever_top_k)
_COMP = TokenCompressor(
    max_bytes=CTX_BYTES,
    mode="triples" if os.getenv("TRIPLES_COMPRESSION") else "bullets",
)

# ── Helpers ────────────────────────────────────────────────────────
def _build_ctx(q: str) -> str:
    return _COMP.compress(_RETR.query(q))

def _handle(job: Dict[str, Any]) -> None:
    ctx = _build_ctx(job["prompt"])
    redis.publish(
        CHAN_OUT,
        {"id": job["id"], "prompt": f"{ctx}\n\n{job['prompt']}" if ctx else job["prompt"]},
    )
    PROM.inc()
    LOG.info("Job %s ✓  ctx=%d bytes", job["id"], len(ctx.encode()))

# ── Main-Loop ──────────────────────────────────────────────────────
def main() -> None:
    LOG.info("Listening on %s", CHAN_IN)
    redis.push_json("llm:worker_ctx:ready", {"ready": True})

    def _grace(*_):
        LOG.info("SIGTERM → shutdown.")
        exit(0)
    signal.signal(signal.SIGTERM, _grace)

    for msg in redis.iter_pubsub(CHAN_IN):
        _handle(msg)

if __name__ == "__main__":                       # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        pass
