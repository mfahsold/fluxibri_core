"""Compatibility wrapper for the renamed package."""
from importlib import import_module
import sys

_module = import_module("llm_local")

# Expose llm_local under the new name
sys.modules[__name__] = _module
