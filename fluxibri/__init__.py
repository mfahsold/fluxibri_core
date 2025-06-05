"""Compatibility wrapper for the renamed package."""
import sys

# Expose this package under the old name for backward compatibility
sys.modules.setdefault("llm_local", sys.modules[__name__])
