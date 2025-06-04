
from __future__ import annotations

import multiprocessing as _mp

import re
import os
from pathlib import Path

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict

"""Centralized configuration using pydantic settings."""
BASE_DIR = Path(__file__).resolve().parent.parent


# ––––– Limits / Misc –––––
MAX_NEW_TOKENS = int(os.environ.get("MAX_NEW_TOKENS", "200"))

BIG_MODEL_WOL_MAC = os.environ.get("BIG_MODEL_WOL_MAC")  # ggf. None
BIG_MODEL_WOL_IP = os.environ.get("BIG_MODEL_WOL_IP", "255.255.255.255")
BIG_MODEL_WOL_PORT = int(os.environ.get("BIG_MODEL_WOL_PORT", "9"))

TOP_K_DOCUMENTS = int(os.environ.get("TOP_K_DOCUMENTS", "5"))


def _calc_orchestrator_port() -> int:
    default = 50051
    ports_file = BASE_DIR / "infra" / "ports.yaml"
    if ports_file.exists():
        try:
            import yaml  # lazy load

            with open(ports_file, "r", encoding="utf-8") as f:
                conf = yaml.safe_load(f) or {}
            if isinstance(conf, dict):
                val = conf.get("orchestrator_grpc_port")
                if val and re.fullmatch(r"\d+", str(val)):
                    default = int(val)
        except Exception:
            pass
    return default


ORCHESTRATOR_GRPC_PORT = _calc_orchestrator_port()

# ––––– Multiprocessing-Start-Methode (v.a. für macOS-PyTest) –––––
if _mp.get_start_method(allow_none=True) != "fork":
    try:
        _mp.set_start_method("fork")
    except RuntimeError:
        # läuft bereits im gewünschten Modus
        pass


# ────────────────────────────────────────────────────────────────
# Convenience-Wrapper
# ────────────────────────────────────────────────────────────────
class Settings(BaseSettings):
    """Central configuration loaded from environment or `.env`."""
    model_config = SettingsConfigDict(
        env_file=".env",
        env_prefix="",
        extra="ignore",
    ) 
    BASE_DIR: Path = BASE_DIR
    FAISS_INDEX_PATH: str = str(BASE_DIR / "context_builder" / "index.faiss")
    DOC_INDEX_PATH: str = str(BASE_DIR / "context_builder" / "faiss_retriever.index")
    EMBEDDING_MODEL_NAME: str = "sentence-transformers/all-MiniLM-L6-v2"
    SMALL_MODEL_PATH: str = str(BASE_DIR / "embeddings" / "models" / "small-llm.bin")
    BIG_MODEL_NAME: str = "gpt2"
    MAX_NEW_TOKENS: int = 200
    BIG_MODEL_WOL_MAC: str | None = None
    BIG_MODEL_WOL_IP: str = "255.255.255.255"
    BIG_MODEL_WOL_PORT: int = 9
    TOP_K_DOCUMENTS: int = 5
    ORCHESTRATOR_GRPC_PORT: int = Field(default_factory=_calc_orchestrator_port)
    

    # ––– nice repr –––
    def __repr__(self) -> str:  # pragma: no cover - debug helper
        items = (
            "ORCHESTRATOR_GRPC_PORT",
            "TOP_K_DOCUMENTS",
            "FAISS_INDEX_PATH",
            "EMBEDDING_MODEL_NAME",
        )
        joined = " ".join(f"{k}={getattr(self, k)}" for k in items)
        return f"<Settings {joined}>"


# ensure fork start method for tests on macOS
if _mp.get_start_method(allow_none=True) != "fork":
    try:
        _mp.set_start_method("fork")
    except RuntimeError:
        pass
