#!/usr/bin/env python
"""
CLI-Orchestrator ░░ 3-Stage Pipeline ░░  v0.7
────────────────────────────────────────────────────────────────────────────
CTX-Builder  →  Small-LLM (Phi-3 Mini)  →  Big-LLM (Mistral-7B)

* Redis-basierte Job-Verkettung  (Pub/Sub + KV-Store für Antworten)
* Health-Check beider llama-cpp-Server vor Start
* Circuit-Breaker nach n Fehlschlägen
* --headless  ⇒  CI-Modus (liest Prompts von STDIN, keine TUI)
* sauberes SIGINT/SIGTERM-Handling
"""
from __future__ import annotations

import argparse, logging, logging.config, os, signal, sys, time, uuid, json
from pathlib import Path
from typing import Dict, Optional

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.health      import ping_host
from orchestrator.settings    import CFG

# ────────────────────────── Logging ────────────────────────────
ROOT     = Path(__file__).resolve().parents[1]
LOG_DIR  = ROOT / "logs"; LOG_DIR.mkdir(exist_ok=True)

_lcfg = yaml.safe_load((ROOT / "logging.yml").read_text())
if "version" not in _lcfg:
    raise RuntimeError("logging.yml fehlt Schlüssel 'version'")
# App-Handler immer auf zentrale Datei umbiegen
if (h := _lcfg["handlers"].get("file_app")) is not None:
    h["filename"] = str(LOG_DIR / "app.log")

logging.config.dictConfig(_lcfg)
LOG = logging.getLogger("orchestrator")

# ────────────────────────── Redis-Kanäle ───────────────────────
redis = RedisHelper(CFG.redis_url)
CH_CTX   = CFG.job_channel_ctx   or "llm:jobs_ctx"
CH_SMALL = CFG.job_channel_small or "llm:jobs_small"
CH_BIG   = CFG.job_channel_big   or "llm:jobs_big"
ANS_PREF = CFG.answer_prefix

# ────────────────────────── Helpers ────────────────────────────
def _await_answer(key: str, timeout: float) -> Optional[str]:
    """Wartet maximal *timeout* s auf eine Antwort & gibt deren Inhalt zurück."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        if msg := redis.pop_json(key):
            return msg["content"]
        time.sleep(0.25)
    return None

def _healthcheck() -> None:
    """Einfacher /v1/models-Ping für beide llama-cpp-Server."""
    targets: Dict[str, str] = {
        "mistral": f"http://127.0.0.1:{CFG.models['mistral']['port']}/v1/models",
        "phi3":    f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/models",
    }
    for name, url in targets.items():
        ping_host(name, url, CFG.health_timeout)

def _grace(_sig: int, _frm) -> None:
    LOG.info("Signal-Interrupt – Orchestrator beendet.")
    sys.exit(0)

for s in (signal.SIGINT, signal.SIGTERM):
    signal.signal(s, _grace)

# ────────────────────────── Main-Loop ──────────────────────────
def main() -> None:
    ap = argparse.ArgumentParser(description="3-Stage LLM Orchestrator")
    ap.add_argument("--headless", action="store_true",
                    help="ohne interaktive Eingabe (liest Prompts von STDIN)")
    args = ap.parse_args()

    _healthcheck()
    if not args.headless:
        print("⮞  Prompt eingeben …  (Ctrl-C beendet)")

    failures = 0                                             # Circuit-Breaker
    for prompt in map(str.rstrip, sys.stdin):
        if not prompt:
            continue

        jid      = str(uuid.uuid4())
        ans_key  = f"{ANS_PREF}{jid}"
        LOG.info("⌁ Job %s – Promptlen %d", jid, len(prompt))

        # Stage 1 – Context-Builder
        redis.publish(CH_CTX, {"id": jid, "prompt": prompt})
        LOG.debug("CTX ➜ %s", CH_CTX)
        if _await_answer(ans_key, CFG.ctx_timeout):
            failures = 0
            continue

        # Stage 2 – Small-LLM
        redis.publish(CH_SMALL, {"id": jid, "prompt": prompt})
        LOG.debug("SMALL ➜ %s", CH_SMALL)
        if _await_answer(ans_key, CFG.small_timeout):
            failures = 0
            continue

        # Stage 3 – Big-LLM (Fallback)
        redis.publish(CH_BIG, {"id": jid, "prompt": prompt})
        LOG.warning("BIG ➜ %s  (Fallback)", CH_BIG)
        answer = _await_answer(ans_key, CFG.big_timeout)

        if not answer:
            failures += 1
            answer = "❌ Timeout – keine Antwort"
            LOG.error("Job %s fehlgeschlagen (%d consecutive)", jid, failures)
        else:
            failures = 0

        if not args.headless:
            print(f"\n=== ANSWER ({jid}) ===\n{answer}\n")

        if failures >= 5:
            LOG.critical("Circuit-Breaker OPEN – beende Orchestrator")
            sys.exit(2)


if __name__ == "__main__":            # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        print("\nbye.")
