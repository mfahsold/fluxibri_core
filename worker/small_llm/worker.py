#!/usr/bin/env python
"""
Small-LLM-Worker v1.1
─────────────────────────────────────────────────────────────
• erzeugt Entwurfs-Antworten + Sofort-Rechenergebnis
• hält Ready-Flag per Heartbeat (TTL 5 min)
• **Auto-Reconnect**: steigt nach Redis-Hiccup automatisch
  wieder in den Pub/Sub-Loop ein
"""
from __future__ import annotations

import logging, logging.config, os, re, signal, sys, threading, time
from pathlib import Path
from typing import Any, Dict

import requests, yaml
from requests.exceptions import ConnectionError as ReqConnErr

from api_clients.redis_helper import RedisHelper
from orchestrator.settings   import CFG
from worker.prom_metrics     import init_prometheus
from .prompts                import build as build_prompt

# ────────────────────────── Logging ──────────────────────────
ROOT = Path(__file__).resolve().parents[2]          # …/llama_local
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
READY_TTL    = 300                         # sec (≈ 5 min)

redis        = RedisHelper(CFG.redis_url)
METRIC       = init_prometheus("small", 9200)

HEADERS      = {"Content-Type": "application/json"}
ARITH_RX     = re.compile(r"^\s*\d+\s*[\+\-\*/]\s*\d+\s*=\s*$")

# ────────────────── Graceful-Shutdown / Heartbeat ─────────────
_running = True
def _grace(*_) -> None:
    global _running
    _running = False
for _sig in (signal.SIGINT, signal.SIGTERM):
    signal.signal(_sig, _grace)

def _heartbeat() -> None:
    """verlängert READY_KEY alle 60 s – verschwindet bei Crash."""
    while _running:
        try:
            redis.client.set(READY_KEY, "1", ex=READY_TTL)
        except Exception:
            LOG.warning("Heartbeat: Redis unreachable")
        time.sleep(60)

# ────────────────────── LLM-Helfer ────────────────────────────
def _call_phi3(prompt: str) -> str:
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
    if ARITH_RX.match(prompt):                         # Rechen-Shortcut
        try:
            return str(eval(prompt.split("=")[0]))     # noqa: S102
        except Exception:
            pass
    try:
        return _call_phi3(prompt)
    except (ReqConnErr, requests.Timeout) as exc:
        LOG.warning("Phi-3 connection issue – %s", exc)
        return "Entschuldigung, aktuell keine Antwort verfügbar."
    except Exception as exc:                           # noqa: BLE001
        LOG.exception("Phi-3 call failed")
        return f"Fehler: {exc}"

# ────────────────────── Job-Handler ───────────────────────────
def _handle(job: Dict[str, Any]) -> None:
    jid, prompt = job["id"], job["prompt"]
    draft = _safe_generate(prompt)

    # Sofort-Antwort (nur Rechenaufgaben)
    if ARITH_RX.match(prompt):
        redis.push_json(f"{ANS_PREF}{jid}", {"id": jid, "content": draft})

    # Draft an Big-Worker weiterreichen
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
    redis.client.set(READY_KEY, "1", ex=READY_TTL)
    threading.Thread(target=_heartbeat, daemon=True).start()
    LOG.info("Listening on %s (ready-key=%s)", CHAN_IN, READY_KEY)

    while _running:
        try:
            # iter_pubsub bricht nur bei Redis-Disconnect ab
            for msg in redis.iter_pubsub(CHAN_IN):
                if not _running:
                    break
                _handle(msg)
            if _running:          # nur wenn Loop ungewöhnlich endete
                LOG.warning("Lost Redis connection – reconnect in 3 s …")
                time.sleep(3)
        except Exception:         # schützt vor End-of-Loop Exceptions
            LOG.exception("Main-loop error – retry in 3 s …")
            time.sleep(3)

    LOG.info("Worker stopped – shutting down.")
    sys.exit(0)

if __name__ == "__main__":
    main()
