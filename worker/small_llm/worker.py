#!/usr/bin/env python
# llama_local/worker/small_llm/worker.py
"""
Small-LLM-Worker (Phi-3 Mini)

* lauscht auf Redis-Channel  ``jobs_small``,
* ruft den lokalen llama-cpp-Server auf,
* legt einen Draft ins Channel ``jobs_big`` (gleiches Job-ID),
* setzt  Ready-Flag ``llm:worker_small:ready``.
"""

from __future__ import annotations

import logging
import logging.config
import os
from pathlib import Path
from typing import Any, Dict

import requests
import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from .prompts import build as build_prompt

# ── Logging ────────────────────────────────────────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)                                     # relativer Pfad für logs/
(ROOT / "logs").mkdir(exist_ok=True)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.small")

# ── Konstanten / Konfiguration ─────────────────────────────────────────
MODEL   = CFG.models["phi3"]
URL     = f"http://127.0.0.1:{MODEL['port']}/v1/chat/completions"
MAX_TOK = int(os.getenv("SMALL_LLM_MAX_TOKENS", "512"))
TIMEOUT = CFG.small_timeout                       # default 60 s

CHAN_IN  = CFG.job_channel_small or CFG.job_channel
CHAN_OUT = CFG.job_channel_big   or CFG.job_channel
ANS_PREF = CFG.answer_prefix

redis    = RedisHelper(CFG.redis_url)
JOBS_CTR = init_prometheus("small", 9200)          # Prometheus-Counter
HEADERS  = {"Content-Type": "application/json"}

# ── Helper ─────────────────────────────────────────────────────────────
def call_phi3(prompt: str) -> str:
    """Ru ft Phi-3 Mini via llama-cpp-Server auf."""
    payload = {
        "model": MODEL.get("name", "phi3"),
        "messages": build_prompt([{"role": "user", "content": prompt}]),
        "stream": False,
        "max_tokens": MAX_TOK,
    }
    r = requests.post(URL, json=payload, headers=HEADERS, timeout=TIMEOUT)
    r.raise_for_status()
    return r.json()["choices"][0]["message"]["content"]


def handle_job(job: Dict[str, Any]) -> None:
    LOG.info(
        "Job %s erhalten. Prompt: %.80s",
        job["id"],
        job["prompt"].replace("\n", " "),
    )
    try:
        draft = call_phi3(job["prompt"])
    except Exception as exc:                        # noqa: BLE001
        LOG.exception("Phi-3 Fehler")
        draft = f"Phi-3 Fehler: {exc}"

    new_job = {
        "id": job["id"],
        "prompt": f"{job['prompt']}\n\n--- Draft (Phi-3) ---\n{draft}",
    }
    redis.publish(CHAN_OUT, new_job)
    JOBS_CTR.inc()
    LOG.info(
        "Job %s an Big-Worker weitergeleitet. Draft-Len: %d chars",
        job["id"],
        len(draft),
    )

# ── Main-Loop ──────────────────────────────────────────────────────────
def main() -> None:
    LOG.info("Listening on %s", CHAN_IN)
    redis.push_json("llm:worker_small:ready", {"ready": True})
    LOG.info("Ready-Flag gesetzt (llm:worker_small:ready)")

    for msg in redis.iter_pubsub(CHAN_IN):
        handle_job(msg)


if __name__ == "__main__":            # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        LOG.info("Worker stopped – bye")
