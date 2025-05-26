#!/usr/bin/env python
"""
Small-LLM-Worker – Entwurfs-Antworten & Sofort-Rechnungen
©2025  v1.0   Matthias

Pipeline:
    ctx-Prompt   →  jobs_small  →  *dieser* Worker
                               →  Draft (Phi-3)  ➟ jobs_big
                               →  Sofort-Antwort (nur arith.) ➟ answers:<jid>

Health:
    • Heartbeat-Key: llm:worker_small:ready  (TTL 5 min)
    • Prometheus Counter auf Port 9200
"""

from __future__ import annotations

import logging
import logging.config
import os
import re
import signal
import sys
import threading
import time
from pathlib import Path
from typing import Any, Dict

import requests
import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from .prompts import build as build_prompt

# ────────────────────────── Logging ──────────────────────────
ROOT = Path(__file__).resolve().parents[2]        # …/llama_local
os.chdir(ROOT)
(ROOT / "logs").mkdir(exist_ok=True)

logging.config.dictConfig(
    yaml.safe_load((ROOT / "logging.yml").read_text())
)
LOG = logging.getLogger("worker.small")

# ─────────────────────── Konfiguration ───────────────────────
MODEL        = CFG.models["phi3"]
URL          = f"http://127.0.0.1:{MODEL['port']}/v1/chat/completions"
MAXTOK       = int(os.getenv("SMALL_LLM_MAX_TOKENS", "512"))
TIMEOUT      = int(os.getenv("SMALL_TIMEOUT_OVERRIDE", CFG.small_timeout))

CHAN_IN      = CFG.job_channel_small or CFG.job_channel
CHAN_OUT     = CFG.job_channel_big   or CFG.job_channel
ANS_PREF     = CFG.answer_prefix

READY_KEY    = "llm:worker_small:ready"
READY_TTL    = 300  # sec

redis        = RedisHelper(CFG.redis_url)
METRIC       = init_prometheus("small", 9200)

HEADERS      = {"Content-Type": "application/json"}
ARITH_RX     = re.compile(r"^\s*\d+\s*[\+\-\*/]\s*\d+\s*=\s*$")   # sehr simple arith. Regex

# ────────────────── Graceful-Shutdown & Heartbeat ─────────────
_running = True


def _grace(*_) -> None:
    """SIGINT/SIGTERM → sauberes Beenden."""
    global _running
    _running = False


for _sig in (signal.SIGINT, signal.SIGTERM):
    signal.signal(_sig, _grace)


def _heartbeat() -> None:
    """Verlängert das Ready-Flag jede Minute – verschwindet bei Crash."""
    while _running:
        try:
            redis.client.set(READY_KEY, "1", ex=READY_TTL)
        except Exception:
            LOG.warning("Heartbeat: Redis unreachable")
        time.sleep(60)


# ───────────────────── LLM-Wrapper ────────────────────────────
def _call_phi3(prompt: str) -> str:
    """Synchroner REST-Aufruf an Phi-3-Mini."""
    payload = {
        "model": MODEL.get("name", "phi-3-mini"),
        "messages": build_prompt([{"role": "user", "content": prompt}]),
        "stream": False,
        "max_tokens": MAXTOK,
    }
    r = requests.post(URL, json=payload, headers=HEADERS, timeout=TIMEOUT)
    r.raise_for_status()
    return r.json()["choices"][0]["message"]["content"]


def _safe_generate(prompt: str) -> str:
    """Fallback-Logik: schnelle Rechenaufgaben direkt, sonst Phi-3-Call."""
    if ARITH_RX.match(prompt):
        try:
            return str(eval(prompt.split("=")[0]))        # noqa: S102 – kontrollierte Eingabe
        except Exception:
            pass

    try:
        return _call_phi3(prompt)
    except Exception as exc:
        LOG.warning("Phi-3 call failed – %s", exc)
        return "Entschuldigung, aktuell keine Antwort verfügbar."


# ───────────────────── Job-Handler ───────────────────────────
def _handle(job: Dict[str, Any]) -> None:
    jid, prompt = job["id"], job["prompt"]
    draft = _safe_generate(prompt)

    # Sofort-Antwort bei Rechenaufgabe
    if ARITH_RX.match(prompt):
        redis.push_json(f"{ANS_PREF}{jid}", {"id": jid, "content": draft})

    # Draft an Big-Worker
    try:
        redis.publish(
            CHAN_OUT,
            {"id": jid, "prompt": f"{prompt}\n\n--- Draft (Phi-3) ---\n{draft}"},
        )
    except Exception:
        LOG.exception("Redis publish failed")

    METRIC.inc()
    LOG.info("Job %s ✓ draft=%d tok", jid, len(draft.split()))


# ───────────────────────── Main-Loop ──────────────────────────
def main() -> None:
    redis.client.set(READY_KEY, "1", ex=READY_TTL)        # initial
    threading.Thread(target=_heartbeat, daemon=True).start()

    LOG.info("Listening on %s (ready-key=%s)", CHAN_IN, READY_KEY)

    for msg in redis.iter_pubsub(CHAN_IN):
        if not _running:
            break
        try:
            _handle(msg)
        except Exception:
            LOG.exception("Unhandled exception")

    LOG.info("Worker stopped")
    sys.exit(0)


if __name__ == "__main__":
    main()
