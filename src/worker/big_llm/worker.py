#!/usr/bin/env python
"""
Big-LLM-Worker – finalisiert Drafts mit Mistral-7B
©2025  v1.0
"""

from __future__ import annotations

import logging
import logging.config
import os
import signal
import sys
import threading
import time
from pathlib import Path
from typing import Any, Dict

import requests
import yaml
from requests.adapters import HTTPAdapter, Retry

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from .prompts import build as build_prompt

# ────────────────────────── Logging ──────────────────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
(ROOT / "logs").mkdir(exist_ok=True)

logging.config.dictConfig(
    yaml.safe_load((ROOT / "logging.yml").read_text())
)
LOG = logging.getLogger("worker.big")

# ─────────────────────── Konfiguration ───────────────────────
MODEL       = CFG.models["mistral"]
MAX_TOK     = int(os.getenv("BIG_LLM_MAX_TOKENS", "256"))
TIMEOUT     = CFG.big_timeout

CHAN_IN     = CFG.job_channel_big or CFG.job_channel
ANS_PREF    = CFG.answer_prefix

READY_KEY   = "llm:worker_big:ready"
READY_TTL   = 300  # sec

redis       = RedisHelper(CFG.redis_url)
METRIC      = init_prometheus("big", 9201)

# ─────────────────── HTTP-Session (Retries) ──────────────────
sess = requests.Session()
sess.mount(
    "http://",
    HTTPAdapter(
        max_retries=Retry(
            total=4,
            backoff_factor=1.5,
            status_forcelist=[500, 502, 503, 504],
            allowed_methods=["POST"],
        )
    ),
)

# ───────────────────── Helper: URL & Call ─────────────────────
def _url() -> str:
    host = MODEL.get("host", "127.0.0.1")
    return f"http://{host}:{MODEL['port']}/v1/chat/completions"


def _call_mistral(prompt: str) -> str:
    """Sends prompt to Mistral REST-server and returns assistant text."""
    payload = {
        "model": MODEL.get("name", "mistral-7b"),
        "messages": build_prompt([{"role": "user", "content": prompt}]),
        "stream": False,
        "max_tokens": MAX_TOK,
    }
    r = sess.post(_url(), json=payload, timeout=TIMEOUT)
    r.raise_for_status()
    return r.json()["choices"][0]["message"]["content"]


# ────────────────────── Job-Handler ───────────────────────────
def _handle(job: Dict[str, Any]) -> None:
    jid, text = job["id"], job["prompt"]
    try:
        answer = _call_mistral(text)
    except Exception as exc:
        LOG.exception("Mistral call failed")
        answer = f"Mistral Fehler: {exc}"

    try:
        redis.push_json(f"{ANS_PREF}{jid}", {"id": jid, "content": answer})
    except Exception:
        LOG.exception("Redis push failed")

    METRIC.inc()
    LOG.info("Job %s ✓ tokens≈%d", jid, len(answer.split()))


# ───────────────────────── Main-Loop ──────────────────────────
_running = True
for _sig in (signal.SIGINT, signal.SIGTERM):
    signal.signal(_sig, lambda *_: (_running := False))


def _heartbeat() -> None:
    while _running:
        try:
            redis.client.set(READY_KEY, "1", ex=READY_TTL)
        except Exception:
            LOG.warning("Heartbeat: Redis unreachable")
        time.sleep(60)


def main() -> None:
    redis.client.set(READY_KEY, "1", ex=READY_TTL)
    threading.Thread(target=_heartbeat, daemon=True).start()

    LOG.info("Listening on %s (ready-key=%s)", CHAN_IN, READY_KEY)

    for msg in redis.iter_pubsub(CHAN_IN):
        if not _running:
            break
        _handle(msg)

    LOG.info("Worker stopped")
    sys.exit(0)


if __name__ == "__main__":
    main()
