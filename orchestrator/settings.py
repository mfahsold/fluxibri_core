#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""
Globales Config-Singleton (CFG)
--------------------------------
* liest config.yml
* expandiert ${ENV:-default}
* absolutisiert Pfade
"""

from __future__ import annotations
import os, re, json, sys
from pathlib import Path
from typing import Any, Dict

import yaml
from pydantic_settings import BaseSettings, SettingsConfigDict

_ENV_RE = re.compile(r"\$\{([^}:]+)(:-([^}]+))?\}")

def _expand(val: str) -> str:
    """Ersetzt ${FOO} bzw. ${FOO:-default} in YAML-Strings."""
    def _sub(m):
        key, _def = m.group(1), m.group(3)
        return os.getenv(key, _def or "")
    return _ENV_RE.sub(_sub, val)


class Settings(BaseSettings):
    # ── Infrastructure ────────────────────────────────────────────
    redis_url: str

    # ── Redis channels / keys ─────────────────────────────────────
    job_channel:       str = "llm:jobs"
    answer_prefix:     str = "llm:answers:"
    job_channel_ctx:   str | None = None
    job_channel_small: str | None = None
    job_channel_big:   str | None = None

    # ── Model-Registry ────────────────────────────────────────────
    models: Dict[str, Dict[str, Any]]

    # ── Logging / Timeouts ────────────────────────────────────────
    log_dir: str = "logs"
    ctx_timeout:    float = 15.0
    small_timeout:  float = 120.0
    big_timeout:    float = 999.0
    health_timeout: float = 10.0

    # ── Retrieval / RAG ───────────────────────────────────────────
    context_index_dir: str
    embedding_model:   str = "sentence-transformers/all-MiniLM-L6-v2"
    retriever_top_k:   int = 12

    # Context-Compressor
    context_mode:    str = "bullets"    # bullets | triples
    ctx_limit_bytes: int = 4096

    # Optional Cloud-Fallback
    big_llm_endpoint: str | None = None
    big_llm_api_key:  str | None = None
    request_timeout:  int | None = None

    # ----------------------------------------------------------------
    model_config = SettingsConfigDict(extra="ignore")

    @classmethod
    def from_yaml(cls, cfg_path: Path | None = None) -> "Settings":
        root = Path(__file__).resolve().parents[1]
        cfg_path = cfg_path or root / "config.yml"
        raw = yaml.safe_load(cfg_path.read_text())

        # env-Expansion
        def walk(o):
            if isinstance(o, dict):
                return {k: walk(v) for k, v in o.items()}
            if isinstance(o, list):
                return [walk(v) for v in o]
            if isinstance(o, str):
                return _expand(o)
            return o
        cfg = walk(raw)

        # Pfade absolutieren
        for m in cfg.get("models", {}).values():
            if "file" in m:
                m["file"] = str((root / m["file"]).resolve())

        for key in ("context_index_dir", "log_dir"):
            if key in cfg:
                cfg[key] = str((root / cfg[key]).resolve())

        return cls(**cfg)


# ── Singleton ------------------------------------------------------
CFG = Settings.from_yaml()

# ── propagate to ENV for sub-processes -----------------------------
os.environ.setdefault("EMB_MODEL", CFG.embedding_model)
os.environ.setdefault("CTX_MODE",  CFG.context_mode)
