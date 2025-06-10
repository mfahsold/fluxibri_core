from __future__ import annotations

# ruff: noqa: E402

"""Central configuration for Fluxibri.

This module defines the :class:`Settings` object used across the project to
read configuration from environment variables and ``.env`` files. It also
contains helper logic for detecting ports and initializing the multiprocessing
start method.
"""

import multiprocessing as _mp

import re
from pathlib import Path
import yaml

from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict

BASE_DIR = Path(__file__).resolve().parent.parent


def _calc_orchestrator_port() -> int:
    """Detect the gRPC port from ``infra/ports.yaml`` if present."""
    default = 9000
    ports_file = BASE_DIR / "infra" / "ports.yaml"
    if ports_file.exists():
        try:
            with open(ports_file, "r", encoding="utf-8") as f:
                conf = yaml.safe_load(f) or {}
            if isinstance(conf, dict):
                val = conf.get("orchestrator_grpc_port")
                if val and re.fullmatch(r"\d+", str(val)):
                    default = int(val)
        except yaml.YAMLError:
            # Invalid YAML ⇒ fall back to default port
            pass
        except Exception:
            # Re-raise unexpected errors like file access issues
            raise
    return default


# ---- Multiprocessing start method (mainly for macOS PyTest) ----
if _mp.get_start_method(allow_none=True) != "fork":
    try:
        _mp.set_start_method("fork")
    except RuntimeError:
        # already running in the desired mode
        pass


# ────────────────────────────────────────────────────────────────
# Convenience-Wrapper
# ────────────────────────────────────────────────────────────────
class Settings(BaseSettings):
    """Central configuration loaded from environment or ``.env``.

    The class provides a single source of truth for runtime configuration.
    Every component should read values through this object instead of
    calling ``os.environ`` directly.
    """

    model_config = SettingsConfigDict(
        env_file=".env",
        env_prefix="",
        extra="ignore",
    )
    BASE_DIR: Path = BASE_DIR
    FAISS_INDEX_PATH: str = str(BASE_DIR / "context_builder" / "index.faiss")
    DOCS_ROOT: Path = BASE_DIR / "docs"
    DOC_INDEX_PATH: str = str(BASE_DIR / "context_builder" / "faiss_retriever.index")
    EMBEDDING_MODEL_NAME: str = "sentence-transformers/all-MiniLM-L6-v2"
    SMALL_MODEL_PATH: str = Field(
        default=str(BASE_DIR / "embeddings" / "models" / "small-llm.bin"),
        validation_alias="PHI3_PATH",
        description="Path to the small LLM (env SMALL_MODEL_PATH or PHI3_PATH)",
    )
    BIG_MODEL_PATH: str = Field(
        default=str(BASE_DIR / "embeddings" / "models" / "big-llm.bin"),
        validation_alias="MISTRAL_PATH",
        description="Path to the large LLM (env BIG_MODEL_PATH or MISTRAL_PATH)",
    )
    BIG_MODEL_NAME: str = "gpt2"
    MAX_NEW_TOKENS: int = 200
    BIG_MODEL_WOL_MAC: str | None = None
    BIG_MODEL_WOL_IP: str = "255.255.255.255"
    BIG_MODEL_WOL_PORT: int = 9
    CTX_DOC_DIR: Path = BASE_DIR / "context_builder" / "documents"
    CTX_PERSIST_PATH: Path = BASE_DIR / "context_builder" / "llama_index.json"
    CTX_EMBED_MODEL: str = "sentence-transformers/all-MiniLM-L6-v2"
    RANKER_MODEL_NAME: str = "cross-encoder/ms-marco-MiniLM-L-6-v2"
    CTX_TOP_K: int = 4
    CTX_STORE: str = Field(
        default="llama",
        validation_alias="CTX_STORE",
        description="Storage backend for the context builder (llama|memvid|hybrid)",
    )
    ORCHESTRATOR_HOST: str = "localhost"
    ORCHESTRATOR_GRPC_PORT: int = Field(default_factory=_calc_orchestrator_port)
    ENABLE_BACKCHANNEL: bool = False
    PROM_PORT: int = 8000
    LOG_LEVEL: str = "INFO"

    # Redis
    REDIS_SERVER_BIN: str = Field(
        default="redis-server",
        validation_alias="REDIS_SERVER_BIN",
    )
    REDIS_HOST: str = "localhost"
    REDIS_PORT: int = 6379
    REDIS_RS_HOST: str = Field(
        default="localhost",
        description="Hostname for RedisSearch (env REDIS_RS_HOST)",
    )
    REDIS_RS_PORT: int = Field(
        default=6379,
        description="Port for RedisSearch (env REDIS_RS_PORT)",
    )
    REDIS_URL: str = "redis://localhost:6379/0"
    REDIS_SKIP_START: bool = False
    REDIS_PUBSUB_TIMEOUT: float = 1.0
    REDIS_CONF: str = Field(
        default=str(BASE_DIR / "redis.conf"),
        validation_alias="REDIS_CONF",
    )
    NODES_FILE: Path = BASE_DIR / "infra" / "nodes.yaml"

    # Energy manager
    ENG_ECO_THRESH: int = Field(
        20,
        description="Battery threshold for eco mode; env ENG_ECO_THRESH",
    )
    ENG_PERF_THRESH: int = Field(
        70,
        description="Battery threshold for performance mode; env ENG_PERF_THRESH",
    )
    ENG_ECO_PV: int = Field(
        30,
        description="PV threshold for eco mode; env ENG_ECO_PV",
    )
    ENG_PERF_PV: int = Field(
        200,
        description="PV threshold for performance mode; env ENG_PERF_PV",
    )
    ENG_PV_FORECAST_URL: str | None = Field(
        default=None,
        description="Endpoint for PV forecast (24h curve); env ENG_PV_FORECAST_URL",
    )
    ENERGY_ENDPOINT: str | None = "http://localhost:8000/energy"

    # ––– nice repr –––
    def __repr__(self) -> str:  # pragma: no cover - debug helper
        items = (
            "ORCHESTRATOR_HOST",
            "ORCHESTRATOR_GRPC_PORT",
            "CTX_TOP_K",
            "CTX_DOC_DIR",
            "CTX_PERSIST_PATH",
            "CTX_EMBED_MODEL",
            "CTX_STORE",
        )
        joined = " ".join(f"{k}={getattr(self, k)}" for k in items)
        return f"<Settings {joined}>"
