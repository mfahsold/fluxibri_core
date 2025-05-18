"""
Provides `build(messages)` – returns a Mistral / Phi-3 chat-formatted
prompt *without* leaking system instructions.

messages: list[dict] with keys `role` and `content`
"""
from __future__ import annotations

from typing import List, Dict

TEMPLATE_SYSTEM = "<|system|>\nYou are an assistant.\n<|end|>\n"
TEMPLATE_USER   = "<|user|>\n{content}\n<|end|>\n"
TEMPLATE_ASSIST = "<|assistant|>\n{content}\n<|end|>\n"

def build(messages: List[Dict[str, str]]) -> List[Dict[str, str]]:
    # We keep the heavy lifting (templating & eos-tokens) inside the server
    # side, here we only forward the raw list so the gguf chat-template
    # can do its job.
    #
    # ✱ If you need a “classic” LLaMA-style prompt you can uncomment below:
    #
    # prompt = TEMPLATE_SYSTEM
    # for m in messages:
    #     tmpl = TEMPLATE_USER if m["role"] == "user" else TEMPLATE_ASSIST
    #     prompt += tmpl.format(content=m["content"])
    # return prompt
    return messages
