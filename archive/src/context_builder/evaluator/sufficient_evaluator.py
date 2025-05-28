#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
Phi-3-gestützter Suffizienz-Check  · v1.1
Gibt True zurück, sobald das LLM mit ›Ja‹ antwortet oder ausfällt.
"""

from __future__ import annotations
import logging
from orchestrator.settings import CFG
import requests

LOG = logging.getLogger("ctx.eval.suff")

URL   = f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/chat/completions"
MODEL = CFG.models['phi3']['name']

def is_context_sufficient(prompt: str, context: str, timeout: float = 10.0) -> bool:
    sys = (
        "Du bist RAG-Experte. Antworte ausschließlich mit „Ja“ oder „Nein“, "
        "ob die Kontext­infos ausreichen, um die Frage korrekt zu beantworten."
    )
    usr = f"Frage:\n{prompt}\n\nKontext:\n{context}\n\nReicht das? (Ja/Nein)"

    try:
        r = requests.post(
            URL,
            json={
                "model": MODEL,
                "messages": [{"role": "system", "content": sys}, {"role": "user", "content": usr}],
                "max_tokens": 3,
                "stream": False,
            },
            timeout=timeout,
        )
        r.raise_for_status()
        answer = r.json()["choices"][0]["message"]["content"].lower()
        return "ja" in answer
    except Exception as exc:
        LOG.debug("Suffizienz-LLM failed (%s) – akzeptiere Kontext", exc)
        return True      # fails open
