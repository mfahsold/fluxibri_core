"""Placeholder Agent API."""

from __future__ import annotations


def generate_agent_response(prompt: str, conversation_id: str) -> str:
    """Return a simple echo response.

    Parameters
    ----------
    prompt:
        The user prompt to respond to.
    conversation_id:
        Identifier for the ongoing conversation.
    """
    return f"[{conversation_id}] {prompt}"
