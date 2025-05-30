"""
Kompatibilitäts-Layer:  ``from orchestrator.settings import Settings``
leitet auf das eigentliche Modul um.
"""
from llm_local.orchestrator.settings import Settings
__all__ = ["Settings"]
