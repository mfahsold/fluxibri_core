#!/usr/bin/env python
# llama_local/api_clients/openai_local.py
"""
Optional Cloud-fallback helper.
If the local Big-LLM fails, workers may call `call_openai()` to
delegate the prompt to the configured OpenAI-compatible endpoint.
"""

from __future__ import annotations

import logging
from typing import Any, Dict, List

import requests
from requests.exceptions import RequestException

from orchestrator.settings import CFG  # ← single, YAML-driven Settings

LOG = logging.getLogger("api_clients.openai")

# ---------------------------------------------------------------------------


def call_openai(messages: List[Dict[str, str]]) -> str:
    """
    Send a ChatCompletion request to the external endpoint defined in *config.yml*.

    Raises
    ------
    RuntimeError
        If the request fails or the response is malformed.
    """
    headers = {
        "Content-Type": "application/json",
        "Authorization": f"Bearer {CFG.big_llm_api_key}",
    }

    payload: Dict[str, Any] = {
        "model": CFG.models["mistral"].get("name", "mistral-7b-instruct"),
        "messages": messages,
        "stream": False,
        "max_tokens": 512,
        "temperature": 0.7,
    }

    try:
        LOG.info("Calling external LLM endpoint %s", CFG.big_llm_endpoint)
        resp = requests.post(
            CFG.big_llm_endpoint,
            json=payload,
            headers=headers,
            timeout=CFG.request_timeout,
        )
        resp.raise_for_status()  
        content = resp.json()["choices"][0]["message"]["content"]
        return content

    except RequestException as exc:
        LOG.error("OpenAI call failed: %s", exc, exc_info=True)  # stacktrace
        raise RuntimeError(f"Cloud fallback failed: {exc}") from exc

    except (KeyError, IndexError, TypeError) as exc:
        LOG.error("Unexpected response schema: %s", exc, exc_info=True)
        raise RuntimeError("Invalid response from cloud model") from exc
