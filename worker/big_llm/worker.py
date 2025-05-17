#!/usr/bin/env python
# llama_local/worker/big_llm/worker.py
"""
Big-LLM-Worker (Mistral 7B)

* lauscht auf Redis-Channel ``jobs_big``,
* ruft den lokalen llama-cpp-Server auf,
* legt die finale Antwort unter ``llm:answers:<job_id>`` ab,
* setzt Ready-Flag ``llm:worker_big:ready``.
"""

from __future__ import annotations

import logging
import logging.config
import os
import signal
from pathlib import Path
from typing import Any, Dict

import requests
import yaml
from requests.adapters import HTTPAdapter, Retry

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from .prompts import build as build_prompt

# ── Logging ────────────────────────────────────────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
(ROOT / "logs").mkdir(exist_ok=True)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.big")

# ── Konstanten / Konfiguration ─────────────────────────────────────────
MODEL   = CFG.models["mistral"]
URL     = f"http://127.0.0.1:{MODEL['port']}/v1/chat/completions"
MAX_TOK = int(os.getenv("BIG_LLM_MAX_TOKENS", "1024"))
TIMEOUT = CFG.big_timeout                         # default 120 s

CHAN_IN  = CFG.job_channel_big or CFG.job_channel
ANS_PREF = CFG.answer_prefix

# ── Infrastruktur ──────────────────────────────────────────────────────
redis    = RedisHelper(CFG.redis_url)
JOBS_CTR = init_prometheus("big", 9201)

sess = requests.Session()
sess.mount(
    "http://",
    HTTPAdapter(
        max_retries=Retry(
            total          = 4,
            backoff_factor = 1.5,
            status_forcelist = [500, 502, 503, 504],
            allowed_methods = ["POST"],
        )
    ),
)

_running = True
def _stop(sig, _f) -> None:            # noqa: D401
    global _running
    LOG.info("Signal %s – shutdown", sig)
    _running = False
for s in (signal.SIGINT, signal.SIGTERM):
    signal.signal(s, _stop)

# ── Helper ─────────────────────────────────────────────────────────────
def call_mistral(prompt: str) -> str:
    payload = {
        "model": MODEL.get("name", "mistral"),
        "messages": build_prompt([{"role": "user", "content": prompt}]),
        "stream": False,
        "max_tokens": MAX_TOK,
    }
    r = sess.post(URL, json=payload, timeout=TIMEOUT)
    r.raise_for_status()
    return r.json()["choices"][0]["message"]["content"]


def handle_job(job: Dict[str, Any]) -> None:
    LOG.info(
        "Job %s erhalten. Prompt: %.80s",
        job["id"],
        job["prompt"].replace("\n", " "),
    )
    try:
        answer = call_mistral(job["prompt"])
    except Exception as exc:                        # noqa: BLE001
        LOG.exception("Mistral Fehler")
        answer = f"Mistral Fehler: {exc}"

    redis.push_json(
        f"{ANS_PREF}{job['id']}",
        {"id": job["id"], "content": answer},
    )
    JOBS_CTR.inc()
    LOG.info(
        "Job %s beantwortet. Tokens: %d. Antwort: %.120s",
        job["id"],
        len(answer.split()),
        answer.replace("\n", " "),
    )

# ── Main-Loop ──────────────────────────────────────────────────────────
def main() -> None:
    LOG.info("Listening on %s", CHAN_IN)
    redis.push_json("llm:worker_big:ready", {"ready": True})
    LOG.info("Ready-Flag gesetzt (llm:worker_big:ready)")

    for job in redis.iter_pubsub(CHAN_IN):
        if not _running:
            break
        handle_job(job)

    LOG.info("Worker stopped")


if __name__ == "__main__":            # pragma: no cover
    main()
