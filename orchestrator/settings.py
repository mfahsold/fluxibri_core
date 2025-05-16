#!/usr/bin/env python
# llama_local/orchestrator/settings.py
from __future__ import annotations

from pathlib import Path
from typing import Any, Dict

import yaml
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    # ── Infrastruktur ──────────────────────────────────────────────
    redis_url: str

    # ── Redis-Channels / Keys ──────────────────────────────────────
    job_channel: str = "llm:jobs"
    answer_prefix: str = "llm:answers:"

    job_channel_small: str | None = None
    job_channel_big:   str | None = None
    answer_prefix_small: str | None = None
    answer_prefix_big:   str | None = None

    # ── Modelle ────────────────────────────────────────────────────
    models: Dict[str, Dict[str, Any]]

    # ── Logging ────────────────────────────────────────────────────
    log_dir: str = "logs"

    # ── Neue konfigurierbare Timeouts (Sekunden) ───────────────────
    small_timeout:  float = 60.0   # Wartezeit auf den Small-LLM-Draft
    big_timeout:    float = 120.0  # Wartezeit auf die Big-LLM-Antwort
    health_timeout: float = 10.0   # HTTP/TCP-Timeout beim Health-Ping

    # ----------------------------------------------------------------
    model_config = SettingsConfigDict(extra="ignore")

    # ----------------------------------------------------------------
    @classmethod
    def from_yaml(cls) -> "Settings":
        """Lädt die Konfiguration aus *config.yml* und liefert ein
        vollständig initialisiertes Settings-Objekt."""
        root      = Path(__file__).resolve().parents[1]   # …/llama_local
        cfg_path  = root / "config.yml"
        cfg_dict: Dict[str, Any] = yaml.safe_load(cfg_path.read_text())

        # Modell-Dateipfade absolutieren, damit Worker aus jedem CWD starten
        for m in cfg_dict.get("models", {}).values():
            if "file" in m:
                m["file"] = str((root / m["file"]).resolve())

        return cls(**cfg_dict)


# Globale, sofort nutzbare Settings-Instanz
CFG = Settings.from_yaml()
