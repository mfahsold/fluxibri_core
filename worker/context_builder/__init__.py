# single authoritative package – move/rename worker copy!
from importlib.metadata import version
__all__ = ["build_context", "INDEX_DIR", "__version__"]
__version__ = version("llm_local")  # optional
