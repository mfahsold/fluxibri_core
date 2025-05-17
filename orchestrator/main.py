#!/usr/bin/env python
"""
3-Stage CLI-Orchestrator v0.6
CTX-Builder → Small-LLM (Phi-3 Mini) → Big-LLM (Mistral-7B)
* Redis KV synchronisation
* automatic circuit-breaker after N consecutive failures
* optional --headless flag for CI (reads prompts from STDIN, no TUI)
"""
from __future__ import annotations
import argparse, logging, logging.config, os, sys, time, uuid
from pathlib import Path
from typing import Dict, Optional

import yaml
from api_clients.redis_helper import RedisHelper
from orchestrator.health      import ping_host
from orchestrator.settings    import CFG

# ── logging ────────────────────────────────────────────────────────────
ROOT     = Path(__file__).resolve().parents[1]
LOG_DIR  = ROOT / "logs"; LOG_DIR.mkdir(exist_ok=True)
conf     = yaml.safe_load((ROOT / "logging.yml").read_text())
conf["handlers"]["file_app"]["filename"] = str(LOG_DIR / "app.log")
logging.config.dictConfig(conf)
LOG = logging.getLogger("orchestrator")

# ── Redis + Channels ───────────────────────────────────────────────────
rds          = RedisHelper(CFG.redis_url)
CH_CTX_IN    = CFG.job_channel_ctx   or "llm:jobs_ctx"
CH_SMALL_IN  = CFG.job_channel_small or "llm:jobs_small"
CH_BIG_IN    = CFG.job_channel_big   or "llm:jobs_big"
ANS_PREF     = CFG.answer_prefix

# ── tiny helpers ───────────────────────────────────────────────────────
def _await(key: str, tout: float) -> Optional[str]:
    t0 = time.time()
    while time.time() - t0 < tout:
        if msg := rds.pop_json(key):
            return msg["content"]
        time.sleep(0.25)
    return None

def _health() -> None:
    targets: Dict[str, str] = {
        "mistral": f"http://127.0.0.1:{CFG.models['mistral']['port']}/v1/models",
        "phi3":    f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/models",
    }
    for name, url in targets.items():
        ping_host(name, url, CFG.health_timeout)

# ── main loop ──────────────────────────────────────────────────────────
def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--headless", action="store_true",
                    help="Run without interactive prompt (stdin only)")
    args = ap.parse_args()

    _health()
    if not args.headless:
        print("Prompt eingeben …  (Ctrl-C beendet)")

    failures = 0                      # circuit-breaker counter
    for prompt in map(str.rstrip, sys.stdin):
        if not prompt:
            continue
        job_id  = str(uuid.uuid4())
        ans_key = f"{ANS_PREF}{job_id}"

        # 1) Context-Builder -----------------------------------------------
        LOG.info("CTX  ➜ %s", CH_CTX_IN)
        rds.publish(CH_CTX_IN, {"id": job_id, "prompt": prompt})
        if _await(ans_key, CFG.ctx_timeout):
            failures = 0;  continue

        # 2) Small LLM ------------------------------------------------------
        LOG.info("SMALL ➜ %s", CH_SMALL_IN)
        rds.publish(CH_SMALL_IN, {"id": job_id, "prompt": prompt})
        if _await(ans_key, CFG.small_timeout):
            failures = 0;  continue

        # 3) Big LLM fallback ----------------------------------------------
        LOG.warning("BIG  ➜ %s", CH_BIG_IN)
        rds.publish(CH_BIG_IN, {"id": job_id, "prompt": prompt})
        answer = _await(ans_key, CFG.big_timeout)
        if answer:
            failures = 0
        else:
            answer = "❌ Timeout – keine Antwort"
            failures += 1
            LOG.error("Job %s failed (%s consecutive)", job_id, failures)

        if not args.headless:
            print(f"\n=== ANSWER ({job_id}) ===\n{answer}\n")

        if failures >= 5:
            LOG.critical("Circuit-breaker open – too many failures")
            sys.exit(2)

if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        print("\nbye.")
