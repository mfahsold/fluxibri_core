#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
CLI-Orchestrator ░░ 3-Stage Pipeline ░░  v0.9
────────────────────────────────────────────────────────────────────────────
CTX-Builder  →  Small-LLM (Phi-3 Mini)  →  Big-LLM (Mistral-7B)

* Redis-basierte Job-Verkettung (request/response via answer_key)
* Health-Check beider llama-cpp-Server vor Start
* Circuit-Breaker nach n Fehlschlägen
* --headless ⇒ CI-Modus (Prompts von STDIN, keine TUI)
* sauberes SIGINT/SIGTERM-Handling
"""
from __future__ import annotations

import argparse
import json
import logging
import logging.config
import os
import signal
import sys
import time
import uuid
from pathlib import Path
from typing import Dict, Optional

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.health import ping_host
from orchestrator.settings import CFG

# ────────────────────────── Logging ──────────────────────────
ROOT = Path(__file__).resolve().parents[1]
LOG_DIR = ROOT / "logs"
LOG_DIR.mkdir(exist_ok=True)

_lcfg = yaml.safe_load((ROOT / "logging.yml").read_text())
if "version" not in _lcfg:
    raise RuntimeError("logging.yml fehlt Schlüssel 'version'")
if (h := _lcfg["handlers"].get("file_app")) is not None:          # zentrale Log-Datei
    h["filename"] = str(LOG_DIR / "app.log")

logging.config.dictConfig(_lcfg)
LOG = logging.getLogger("orchestrator")

# ────────────────────────── Redis-Kanäle ─────────────────────
redis = RedisHelper(CFG.redis_url)
CH_CTX   = CFG.job_channel_ctx   or "llm:jobs_ctx"
CH_SMALL = CFG.job_channel_small or "llm:jobs_small"
CH_BIG   = CFG.job_channel_big   or "llm:jobs_big"
ANS_PREF = CFG.answer_prefix

# ────────────────────────── Helpers ──────────────────────────
def _await_answer(key: str, timeout: float) -> Optional[str]:
    """
    Blockiert bis *timeout* s auf ‹key› und gibt den String-Inhalt zurück.

    Benutzt bevorzugt die neue RedisHelper-Methode `wait_for_json`;
    fällt ansonsten auf aktives Polling mit `getdel` zurück.
    """
    if hasattr(redis, "wait_for_json"):          # neue Helper-API
        msg = redis.wait_for_json(key, timeout)
    else:                                        # Fallback-Polling (≤ v0.8 Helper)
        deadline = time.time() + timeout
        msg = None
        while time.time() < deadline:
            msg = redis.pop_json(key)
            if msg:
                break
            time.sleep(0.25)

    if not msg:
        return None

    # Robust: akzeptiere str- oder dict-Payload
    if isinstance(msg, dict):
        return msg.get("answer") or msg.get("content") or msg.get("prompt")
    return msg

def _healthcheck() -> None:
    """Ping beide llama-cpp-Instanzen via /v1/models."""
    targets: Dict[str, str] = {
        "mistral": f"http://127.0.0.1:{CFG.models['mistral']['port']}/v1/models",
        "phi3":    f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/models",
    }
    for name, url in targets.items():
        ping_host(name, url, CFG.health_timeout)

def _grace(_sig: int, _frm) -> None:
    LOG.info("Signal-Interrupt – Orchestrator beendet.")
    sys.exit(0)

for _sig in (signal.SIGINT, signal.SIGTERM):
    signal.signal(_sig, _grace)

# ────────────────────────── Main-Loop ─────────────────────────
def main() -> None:
    ap = argparse.ArgumentParser(description="3-Stage LLM-Orchestrator (request/response)")
    ap.add_argument(
        "--headless", action="store_true",
        help="keine Eingabe-Aufforderung – liest Prompts von STDIN"
    )
    args = ap.parse_args()

    _healthcheck()

    if not args.headless:
        print("⮞  Prompt eingeben …  (Ctrl-C beendet)")

    # Hinweis, falls der Context-Index noch gebaut wird
    if not redis.client.get("llm:ctx:index_loaded"):
        LOG.warning("⚠️  Context-Index noch nicht bereit – Worker warten evtl. …")

    failures = 0                                     # Circuit-Breaker-Zähler

    for prompt in map(str.rstrip, sys.stdin):        # liest Zeilen von STDIN
        if not prompt:
            continue

        jid     = str(uuid.uuid4())
        ans_key = f"{ANS_PREF}{jid}"
        LOG.info("⌁ Job %s – Promptlen %d", jid, len(prompt))

        # ───────── Stage 1 – Context-Builder ─────────
        ctx_job = {"id": jid, "prompt": prompt, "answer_key": ans_key}
        redis.publish(CH_CTX, ctx_job)
        LOG.debug("CTX ➜ %s [warte Kontext…]", CH_CTX)
        ctx_prompt = _await_answer(ans_key, CFG.small_timeout)
        if ctx_prompt is None:
            LOG.error("Kontext-Worker: keine Antwort für Job %s erhalten !", jid)
            failures += 1
            continue
        failures = 0

        # ───────── Stage 2 – Small-LLM ───────────────
        sllm_job = {"id": jid, "prompt": ctx_prompt, "answer_key": ans_key}
        redis.publish(CH_SMALL, sllm_job)
        LOG.debug("SMALL ➜ %s [warte Small-LLM…]", CH_SMALL)
        answer = _await_answer(ans_key, CFG.small_timeout)

        # Wenn Small-LLM nicht liefert, Fallback → Big-LLM
        if answer is None:
            LOG.warning("Small-LLM: keine Antwort, wechsle zu Big-LLM.")
            big_job = {"id": jid, "prompt": ctx_prompt, "answer_key": ans_key}
            redis.publish(CH_BIG, big_job)
            LOG.warning("BIG ➜ %s (Fallback) [warte Big-LLM…]", CH_BIG)
            answer = _await_answer(ans_key, CFG.big_timeout)

        # ───────── Ergebnis-Handling ──────────────────
        if answer is None:
            failures += 1
            LOG.error("Big-LLM: keine Antwort, Job %s fehlgeschlagen (%d consecutive)",
                      jid, failures)
            answer = "❌ Timeout – keine Antwort"
        else:
            failures = 0

        if not args.headless:
            print(f"\n=== ANSWER ({jid}) ===\n{answer}\n")

        if failures >= 5:
            LOG.critical("Circuit-Breaker OPEN – beende Orchestrator")
            sys.exit(2)

if __name__ == "__main__":           # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        print("\nbye.")
