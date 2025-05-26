#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Lightweight Feedback-Collector v0.1
──────────────────────────────────────────────────────────────
Speichert Nutzer-Feedback in Redis-Listen:
    • llm:feedback:👍     für positives
    • llm:feedback:👎     für negatives
    • llm:feedback:free   für Freitext
"""

from __future__ import annotations
import logging, json, time
from typing import Literal

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG

LOG    = logging.getLogger("ctx.feedback")
redis  = RedisHelper(CFG.redis_url)

KeyPos = "llm:feedback:👍"
KeyNeg = "llm:feedback:👎"
KeyTxt = "llm:feedback:free"

def record_rating(job_id: str, good: bool) -> None:
    key = KeyPos if good else KeyNeg
    redis.client.lpush(key, job_id)
    LOG.info("Feedback %s for job %s", "👍" if good else "👎", job_id)

def record_comment(job_id: str, text: str) -> None:
    entry = {"id": job_id, "ts": int(time.time()), "text": text}
    redis.client.lpush(KeyTxt, json.dumps(entry, ensure_ascii=False))
    LOG.info("Feedback ✎ for job %s (len=%d)", job_id, len(text))

# quick-test -----------------------------------------------------------
if __name__ == "__main__":    # pragma: no cover
    record_rating("demo-123", True)
    record_comment("demo-123", "Kontext war super hilfreich!")
