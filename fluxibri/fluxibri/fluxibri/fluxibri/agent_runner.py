from __future__ import annotations

import redis

from fluxibri.common.settings import Settings
from fluxibri.orchestrator.core import generate_response


def _get_client() -> redis.Redis:
    cfg = Settings()
    return redis.Redis(host=cfg.REDIS_HOST, port=cfg.REDIS_PORT, decode_responses=True)


def generate_agent_response(
    prompt: str, *, conversation_id: str, client: redis.Redis | None = None
) -> str:
    """Generate a response and store conversation history in Redis."""
    client = client or _get_client()
    key = f"conv:{conversation_id}"
    history = client.lrange(key, 0, -1)
    combined_prompt = "\n".join(history + [prompt]) if history else prompt
    answer = generate_response(combined_prompt)
    client.rpush(key, prompt, answer)
    return answer
