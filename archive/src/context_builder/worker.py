#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Context-Builder-Worker · v1.2
──────────────────────────────────────────────────────────────
• Graph- oder FAISS-Retrieval (+ MMR)
• Adaptive Kompression (Code/Text + LLM-Assist)
• Phi-3-Suffizienz-Gate
• Heartbeat + Prometheus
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

# gemeinsames CB-Paket (alle Algorithmen)
from context_builder.retriever.minirag_adapter import Retriever
from context_builder.compressor.compressor import TokenCompressor
from context_builder.evaluator.sufficient_evaluator import is_context_sufficient

# ────────── Logging ──────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.ctx")

# ────────── Konstanten ───────
CHAN_IN   = CFG.job_channel_ctx or "llm:jobs_ctx"
CTX_BYTES = CFG.ctx_limit_bytes

redis = RedisHelper(CFG.redis_url)
PROM  = init_prometheus("ctx", 9199)

# ────────── Singletons ───────
_RETR = Retriever(top_k=CFG.retriever_top_k)
_COMP = TokenCompressor(
    max_bytes=CTX_BYTES,
    mode="adaptive",
    content_type="auto",
)

# ────────── Pipeline helper ───
def _build_ctx(prompt: str, *, ensure_ok: bool = True) -> str:
    k        = CFG.retriever_top_k
    chunks   = _RETR.query(prompt, k=k)
    summary  = _COMP.compress(chunks)

    if ensure_ok:
        try:
            if not is_context_sufficient(prompt, summary):
                LOG.info("⇢ Kontext zu dünn – doppeltes k")
                chunks  = _RETR.query(prompt, k=k * 2)
                summary = _COMP.compress(chunks)
        except Exception as exc:      # fails open
            LOG.warning("Suffizienz-Check failed (%s) – nutze Kontext trotzdem", exc)

    return summary

def _handle(job: Dict[str, Any]) -> None:
    prompt     = job.get("prompt", "")
    answer_key = job.get("answer_key") or f"{CFG.answer_prefix}{job['id']}"

    ctx = _build_ctx(prompt)
    full_prompt = f"{ctx}\n\n{prompt}" if ctx else prompt

    redis.push_json(answer_key, {"id": job["id"], "prompt": full_prompt, "context": ctx})
    PROM.inc()
    LOG.info("Job %s ✓ ctx=%d bytes → %s", job["id"], len(ctx.encode()), answer_key)

# ────────── Main loop ─────────
def main() -> None:
    while not redis.client.get("llm:ctx:index_loaded"):
        LOG.info("⏳ warte auf Kontext-Index …")
        time.sleep(1)

    redis.client.set("llm:worker_ctx:ready", "1", ex=300)
    LOG.info("Ctx-Worker hört auf «%s»", CHAN_IN)

    signal.signal(signal.SIGTERM, lambda *_: exit(0))

    for msg in redis.iter_pubsub(CHAN_IN):
        try:
            _handle(msg)
        except Exception:           # noqa: BLE001
            LOG.exception("Unhandled exception in ctx-worker")

if __name__ == "__main__":          # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        pass
