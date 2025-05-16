# worker/big_llm/__init__.py
"""
Worker für den *großen* LLM-Server (Mistral 7B / Port 8001).
"""

from importlib.metadata import version, PackageNotFoundError

try:
    __version__ = version(__name__)
except PackageNotFoundError:
    __version__ = "0.dev"

# Stellt build_prompt im Paket-Namespace bereit
from .prompts import build as build_prompt  # noqa: F401
