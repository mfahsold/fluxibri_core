#!/usr/bin/env python
# llama_local/api_clients/openai_local.py
"""
Cloud-Fallback Helper – ruft nur an, wenn Endpoint & API-Key gesetzt sind.
"""

from __future__ import annotations
import logging
from typing import Any, Dict, List

import requests
from requests.exceptions import RequestException
from orchestrator.settings import CFG

LOG = logging.getLogger("api_clients.openai")

# ───────────────────────────────────────────────────
def _fallback_disabled() -> bool:
    return not (CFG.big_llm_endpoint and CFG.big_llm_api_key)

def call_openai(messages: List[Dict[str, str]]) -> str:
    """
    Delegiert an externes Chat-Completion-API.
    Gibt RuntimeError zurück, wenn deaktiviert oder fehlerhaft.
    """
    if _fallback_disabled():
        raise RuntimeError("Cloud fallback disabled in config.yml")

    headers = {
        "Content-Type": "application/json",
        "Authorization": f"Bearer {CFG.big_llm_api_key}",
    }
    payload: Dict[str, Any] = {
        "model": CFG.models["mistral"].get("name", "mistral-7b-instruct"),
        "messages": messages,
        "stream": False,
        "max_tokens": 512,
    }

    try:
        LOG.info("Calling external LLM endpoint %s", CFG.big_llm_endpoint)
        resp = requests.post(CFG.big_llm_endpoint, json=payload,
                             headers=headers, timeout=CFG.request_timeout)
        resp.raise_for_status()
        return resp.json()["choices"][0]["message"]["content"]

    except RequestException as exc:
        LOG.error("OpenAI call failed: %s", exc, exc_info=True)
        raise RuntimeError(f"Cloud fallback failed: {exc}") from exc

    except (KeyError, IndexError, TypeError) as exc:
        LOG.error("Unexpected response schema: %s", exc, exc_info=True)
        raise RuntimeError("Invalid response from cloud model") from exc
