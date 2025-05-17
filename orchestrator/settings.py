#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""
llama_local/orchestrator/settings.py
------------------------------------

Project-wide configuration singleton (*CFG*).
Fully compatible with Pydantic ≥ 2.7 and the new Context-Builder stage.
"""

from __future__ import annotations

from pathlib import Path
from typing import Any, Dict

import yaml
from pydantic_settings import BaseSettings, SettingsConfigDict

# ------------------------------------------------------------------ #
# Helper constant – avoids cls.context_index_dir access in classmethod
_DEFAULT_INDEX_DIR = "data/index"
# ------------------------------------------------------------------ #


class Settings(BaseSettings):
    # ─────────────── Infrastructure ────────────────────────────────
    redis_url: str                                    # e.g. redis://127.0.0.1:6379/0

    # ─────────────── Redis channels / keys ─────────────────────────
    job_channel:        str = "llm:jobs"
    answer_prefix:      str = "llm:answers:"

    job_channel_ctx:    str | None = None             # NEW: context stage
    job_channel_small:  str | None = None
    job_channel_big:    str | None = None

    # ─────────────── Models (from YAML) ────────────────────────────
    models: Dict[str, Dict[str, Any]]

    # ─────────────── Logging ───────────────────────────────────────
    log_dir: str = "logs"

    # ─────────────── Time-outs (s) ─────────────────────────────────
    ctx_timeout:    float = 15.0                      # NEW
    small_timeout:  float = 60.0
    big_timeout:    float = 180.0
    health_timeout: float = 10.0

    # ─────────────── Context-Builder knobs ─────────────────────────
    context_index_dir:      str  = _DEFAULT_INDEX_DIR       # FAISS/HNSW dir
    embedding_model:        str  = "sentence-transformers/all-MiniLM-L6-v2"
    retriever_top_k:        int  = 8
    rewrite_prompt_max_tok: int  = 256

    # ----------------------------------------------------------------
    model_config = SettingsConfigDict(extra="ignore")  # ignore unknown YAML keys

    # ----------------------------------------------------------------
    @classmethod
    def from_yaml(cls) -> "Settings":
        """
        Parse *config.yml* once and return a fully initialised Settings instance.
        All relative disk paths are absolutised so that worker processes may
        freely `os.chdir()` without breaking references.
        """
        root     = Path(__file__).resolve().parents[1]    # …/llama_local
        cfg_path = root / "config.yml"
        cfg_dict: Dict[str, Any] = yaml.safe_load(cfg_path.read_text())

        # Absolutise model-files
        for m in cfg_dict.get("models", {}).values():
            if "file" in m:
                m["file"] = str((root / m["file"]).resolve())

        # Absolutise context-index dir
        idx_dir = cfg_dict.get("context_index_dir", _DEFAULT_INDEX_DIR)
        cfg_dict["context_index_dir"] = str((root / idx_dir).resolve())

        return cls(**cfg_dict)


# ------------------------------------------------------------------ #
# Export globally usable singleton
CFG = Settings.from_yaml()
# ------------------------------------------------------------------ #
