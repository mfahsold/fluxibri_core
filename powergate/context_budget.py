"""Fit checks for text prompts on a worker with a configured slot window."""


COUNT_PATHS = {
    "chat": "/v1/chat/completions/input_tokens",
    "responses": "/v1/responses/input_tokens",
}


def count_request(mode, payload):
    """Translate a finalized, tool-free chat body to the worker's count API."""
    messages = payload.get("messages")
    if not isinstance(messages, list) or not messages or payload.get("tools"):
        return None
    inputs = []
    for message in messages:
        if not isinstance(message, dict) or message.get("role") not in ("system", "developer", "user", "assistant"):
            return None
        content = message.get("content")
        if isinstance(content, list) and all(isinstance(part, dict) and part.get("type") == "text"
                                            and isinstance(part.get("text"), str) for part in content):
            content = [{"type": "input_text", "text": part["text"]} for part in content]
        elif not isinstance(content, str):
            return None
        if message.get("tool_calls"):
            return None
        inputs.append({"role": message["role"], "content": content})
    if mode == "chat":
        return COUNT_PATHS[mode], payload
    body = {"model": payload["model"], "input": inputs}
    for field in (
        "chat_template_kwargs",
        "enable_thinking",
        "reasoning",
        "reasoning_budget_tokens",
    ):
        if field in payload:
            body[field] = payload[field]
    return COUNT_PATHS[mode], body


def reserve_completion(payload, default):
    """Use one explicit cap for the count check and the following generation."""
    caps = (payload.pop("max_completion_tokens", None), payload.get("max_tokens"))
    explicit = [cap for cap in caps if type(cap) is int and cap > 0]
    reserve = min(explicit) if explicit else default
    payload["max_tokens"] = reserve
    return reserve


def fit_completion(payload, reserve, room):
    """Cap the answer allowance to the room the worker's window still has.

    The policy budget is a ceiling, not a demand: a worker that has 8192
    tokens of window cannot hand out 8192 answer tokens on top of a prompt.
    The gate grants what fits and refuses only when the prompt alone leaves
    no room.
    """
    allowed = reserve if reserve <= room else room
    if allowed < 1:
        return 0
    payload["max_tokens"] = allowed
    return allowed
