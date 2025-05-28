# worker/small_llm/__init__.py
from importlib.metadata import version, PackageNotFoundError
try:
    __version__ = version(__name__)
except PackageNotFoundError:
    __version__ = "0.dev"

from .prompts import build as build_prompt      # noqa: F401
