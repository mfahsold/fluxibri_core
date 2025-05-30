"""
Alias‐Paket für Tests – mappt auf unseren Phi-Stub.
"""
from llm_local.workers.small_phi.worker import Worker          # noqa: F401
from .prompts import SYSTEM_PROMPT, build_prompt               # noqa: F401

__all__ = ["Worker", "SYSTEM_PROMPT", "build_prompt"]
