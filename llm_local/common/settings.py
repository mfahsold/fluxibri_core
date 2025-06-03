# llm_local/common/settings.py
"""
Zentrale Konfigurations-Konstanten & Helper-Klasse ``Settings``.
Alle Werte können via Umgebungsvariablen überschrieben werden.
"""

from __future__ import annotations

import multiprocessing as _mp
import os
import re
from pathlib import Path

# ––––– Basisverzeichnis –––––
BASE_DIR = Path(__file__).resolve().parent.parent

# ––––– Pfade / Modelle –––––
FAISS_INDEX_PATH = os.environ.get(
    "FAISS_INDEX_PATH", str(BASE_DIR / "context_builder" / "index.faiss")
)
DOC_INDEX_PATH = os.environ.get(
    "DOC_INDEX_PATH", str(BASE_DIR / "context_builder" / "faiss_retriever.index")
)
EMBEDDING_MODEL_NAME = os.environ.get(
    "EMBEDDING_MODEL_NAME", "sentence-transformers/all-MiniLM-L6-v2"
)

SMALL_MODEL_PATH = os.environ.get(
    "SMALL_MODEL_PATH", str(BASE_DIR / "embeddings" / "models" / "small-llm.bin")
)
BIG_MODEL_NAME = os.environ.get("BIG_MODEL_NAME", "gpt2")

# ––––– Limits / Misc –––––
MAX_NEW_TOKENS = int(os.environ.get("MAX_NEW_TOKENS", "200"))

BIG_MODEL_WOL_MAC = os.environ.get("BIG_MODEL_WOL_MAC")  # ggf. None
BIG_MODEL_WOL_IP = os.environ.get("BIG_MODEL_WOL_IP", "255.255.255.255")
BIG_MODEL_WOL_PORT = int(os.environ.get("BIG_MODEL_WOL_PORT", "9"))

TOP_K_DOCUMENTS = int(os.environ.get("TOP_K_DOCUMENTS", "5"))


# ––––– Helper: gRPC-Port dynamisch aus infra/ports.yaml + ENV –––––
def _calc_orchestrator_port() -> int:
    default = 50051
    ports_file = BASE_DIR / "infra" / "ports.yaml"
    if ports_file.exists():
        try:
            import yaml  # lazy-import, nur wenn Datei existiert

            with open(ports_file, "r", encoding="utf-8") as f:
                conf = yaml.safe_load(f) or {}
            if isinstance(conf, dict):
                val = conf.get("orchestrator_grpc_port")
                if val and re.fullmatch(r"\d+", str(val)):
                    default = int(val)
        except Exception:
            pass
    return int(os.environ.get("ORCHESTRATOR_GRPC_PORT", default))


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
class Settings:  # noqa: D401
    """Zugriff auf alle Konfig-Werte als Attribute (Snapshot zum Instanzzeitpunkt)."""

    def __init__(self):
        self.BASE_DIR = BASE_DIR

        self.FAISS_INDEX_PATH = FAISS_INDEX_PATH
        self.DOC_INDEX_PATH = DOC_INDEX_PATH

        self.EMBEDDING_MODEL_NAME = EMBEDDING_MODEL_NAME

        self.SMALL_MODEL_PATH = SMALL_MODEL_PATH
        self.BIG_MODEL_NAME = BIG_MODEL_NAME

        self.MAX_NEW_TOKENS = MAX_NEW_TOKENS

        self.BIG_MODEL_WOL_MAC = BIG_MODEL_WOL_MAC
        self.BIG_MODEL_WOL_IP = BIG_MODEL_WOL_IP
        self.BIG_MODEL_WOL_PORT = BIG_MODEL_WOL_PORT

        # Aktueller Port zum Instanziierungs-Zeitpunkt:
        self.ORCHESTRATOR_GRPC_PORT = _calc_orchestrator_port()

        self.TOP_K_DOCUMENTS = TOP_K_DOCUMENTS

    # ––– nice repr –––
    def __repr__(self) -> str:  # noqa: D401
        items = (
            "ORCHESTRATOR_GRPC_PORT",
            "TOP_K_DOCUMENTS",
            "FAISS_INDEX_PATH",
            "EMBEDDING_MODEL_NAME",
        )
        joined = " ".join(f"{k}={getattr(self, k)}" for k in items)
        return f"<Settings {joined}>"
