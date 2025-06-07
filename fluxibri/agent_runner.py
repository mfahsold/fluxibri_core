"""Experimental conversation agent using Redis as memory."""
from __future__ import annotations

import logging

import redis

from fluxibri.common.settings import Settings
from fluxibri.orchestrator.core import generate_response

_LOG = logging.getLogger("agent.runner")


def generate_agent_response(prompt: str, conversation_id: str = "default") -> str:
    """Generate an answer using the agent path with simple Redis memory."""
    cfg = Settings()
    client = redis.Redis(host=cfg.REDIS_HOST, port=cfg.REDIS_PORT, decode_responses=True)
    key = f"conv:{conversation_id}"
    history = client.lrange(key, 0, -1) or []

    context = "\n".join(history)
    combined = f"{context}\nUSER: {prompt}" if context else f"USER: {prompt}"
    _LOG.debug("combined prompt: %s", combined[:120])

    answer = generate_response(combined, use_langchain=True)
    client.rpush(key, f"USER: {prompt}", f"ASSISTANT: {answer}")

    return answer
