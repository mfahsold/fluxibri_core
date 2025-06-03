# tests/common/test_settings.py

import os
import pytest
from llm_local.common.settings import Settings, BASE_DIR, ORCHESTRATOR_GRPC_PORT

def test_settings_default_values():
    """
    Prüft, dass Settings() die korrekten Default-Attribute enthält.
    """
    s = Settings()
    # BASE_DIR sollte mit dem Projekt-Root enden
    assert str(s.BASE_DIR).endswith("llm_local")
    # ORCHESTRATOR_GRPC_PORT ist Default 50051, sofern nicht in infra/ports.yaml anders definiert
    assert isinstance(s.ORCHESTRATOR_GRPC_PORT, int)

def test_settings_env_override(monkeypatch):
    """
    Prüft, dass eine Umgebungsvariable ORCHESTRATOR_GRPC_PORT das Attribut überschreibt.
    """
    monkeypatch.setenv("ORCHESTRATOR_GRPC_PORT", "60123")
    s2 = Settings()
    assert s2.ORCHESTRATOR_GRPC_PORT == 60123
