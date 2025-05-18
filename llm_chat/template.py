"""
llm_chat.template  – central chat-template helper  v0.1
-------------------------------------------------------
* Gives llama-cpp-server exactly the list-of-dicts it expects.
* Keeps “system” / “user” / “assistant” handling in one place.
"""
from __future__ import annotations
from typing import List, Dict, Optional


def make_messages(role: str,
                  content: str,
                  system: Optional[str] = None) -> List[Dict[str, str]]:
    """Return a minimal OpenAI-style message list."""
    msgs: List[Dict[str, str]] = []
    if system:
        msgs.append({"role": "system", "content": system})
    msgs.append({"role": role, "content": content})
    return msgs
