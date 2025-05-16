#!/usr/bin/env python
"""
CLI-Orchestrator

stdin-Prompt  →  llm:jobs_small (Phi-3)
⏱ wartet CFG.small_timeout s; bei Fehler/Timeout  →  llm:jobs_big (Mistral-7B)
Antwort      ←  llm:answers:<id>  und Print
"""

from __future__ import annotations

import logging
import logging.config
import os
import sys
import time
import uuid
from pathlib import Path
from typing import Dict, Optional

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.health import ping
from orchestrator.settings import CFG

# ── Logging ────────────────────────────────────────────────────────────
ROOT = Path(__file__).resolve().parents[1]        # …/llama_local
LOG_DIR = ROOT / "logs"
LOG_DIR.mkdir(exist_ok=True)

conf = yaml.safe_load((ROOT / "logging.yml").read_text())
conf["handlers"]["file_app"]["filename"] = str(LOG_DIR / "app.log")
logging.config.dictConfig(conf)
LOG = logging.getLogger("orchestrator")

# ── Redis ──────────────────────────────────────────────────────────────
rds = RedisHelper(CFG.redis_url)

# ── Health-Check ───────────────────────────────────────────────────────
TARGETS: Dict[str, str] = {
    "mistral": "http://127.0.0.1:8001/v1/models",
    "phi3":    "http://127.0.0.1:8002/v1/models",
}


def health_report() -> None:
    """Prüft, ob Modell-Server & Redis erreichbar sind (konfigurierbarer Timeout)."""
    for name, url in TARGETS.items():
        try:
            ping(name, url, CFG.health_timeout)     # ⇦ jetzt 10 s statt 2 s
        except Exception as exc:                    # noqa: BLE001
            LOG.error("%s NICHT erreichbar → %s", name, exc)
            sys.exit(1)
        LOG.info("%s erreichbar (%s)", name, url)


# ── Channels ───────────────────────────────────────────────────────────
PRIMARY_CH = CFG.job_channel_small or CFG.job_channel
FALLBACK_CH = CFG.job_channel_big or CFG.job_channel
ANS_PREF = CFG.answer_prefix


def await_answer(key: str, timeout: float) -> Optional[str]:
    """Pollt Redis bis zum Timeout nach einer Antwort."""
    start = time.time()
    while time.time() - start < timeout:
        if ans := rds.pop_json(key):
            return ans["content"]
        time.sleep(0.25)
    return None


# ── Main-Loop ──────────────────────────────────────────────────────────
def main() -> None:
    health_report()
    print("Prompt eingeben … (Ctrl-C zum Beenden)")
    for prompt in map(str.rstrip, sys.stdin):
        if not prompt:
            continue
        job_id = str(uuid.uuid4())
        ans_key = f"{ANS_PREF}{job_id}"

        LOG.info("➜ Job %s → %s", job_id, PRIMARY_CH)
        rds.publish(PRIMARY_CH, {"id": job_id, "prompt": prompt})
        answer = await_answer(ans_key, CFG.small_timeout)

        if answer is None or answer.startswith("Phi-3 Fehler"):
            LOG.warning("⚠️  Fallback %s → %s", job_id, FALLBACK_CH)
            rds.publish(FALLBACK_CH, {"id": job_id, "prompt": prompt})
            answer = await_answer(ans_key, CFG.big_timeout) or "❌ Timeout – keine Antwort"

        print(f"\n=== ANSWER ({job_id}) ===\n{answer}\n")


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        print("\nbye.")
