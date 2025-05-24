#!/usr/bin/env python
"""
Context-Builder-Worker ░░ Modular RAG Pipeline ░░
─────────────────────────────────────────────────────────────
• Semantisch chunking-basierte Retrieval-Stage (FAISS + MiniLM)
• Suffizienz-Check des Kontextes via Mini-LLM (Phi-3)
• Adaptive Kompression (Bullets/Triples/Content-Type, LLM-fähig)
• Antwortet gezielt auf den übergebenen "answer_key"
• Setzt Heartbeat & Prometheus-Metrics für Monitoring
©2025  v1.0
"""

from __future__ import annotations

import logging
import logging.config
import os
import signal
import time
from pathlib import Path
from typing import Any, Dict

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from worker.context_builder.retriever.retriever import Retriever
from worker.context_builder.compressor.compressor import TokenCompressor
from worker.context_builder.evaluator.sufficient_evaluator import is_context_sufficient

# ────────────── Logging ──────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.context")

# ────────── Channels / Consts ────────
CHAN_IN = CFG.job_channel_ctx   or "llm:jobs_ctx"
CHAN_OUT = CFG.job_channel_small or "llm:jobs_small"
CTX_BYTES = CFG.ctx_limit_bytes

redis = RedisHelper(CFG.redis_url)
PROM = init_prometheus("ctx", 9199)

# Modular Init (warm-cache)
_RETR = Retriever(top_k=CFG.retriever_top_k)
# NEU: Adaptive/Content-Aware Kompression, default "adaptive" mode
_COMP = TokenCompressor(
    max_bytes=CTX_BYTES,
    mode="adaptive",           # "adaptive" erkennt Text/Code und wählt automatisch die beste Strategie
    content_type="auto"        # automatische Content-Type-Erkennung
)

# ────────────── Helper: Dynamische Kontext-Generierung ──────────────
def _build_ctx(query: str, min_sufficient: bool = True, answer_llm=True) -> str:
    """
    Nutzt Retriever & TokenCompressor, prüft via LLM-Suffizienz-Evaluator,
    holt ggf. mehr Chunks, falls Kontext laut Mini-LLM nicht reicht.
    """
    k = CFG.retriever_top_k
    chunks = _RETR.query(query, k=k)
    summary = _COMP.compress(chunks)
    # Suffizienz-Check via LLM (Phi-3) – nur wenn aktiviert
    if min_sufficient and answer_llm:
        try:
            if not is_context_sufficient(query, summary):
                LOG.info("Kontext nicht ausreichend – hole mehr Chunks…")
                chunks = _RETR.query(query, k=k*2)
                summary = _COMP.compress(chunks)
        except Exception as exc:
            LOG.warning("Suffizienz-Prüfung fehlgeschlagen (%s) – nutze Kontext wie er ist.", exc)
    return summary

# ────────────── Core Handler ──────────────
def _handle(job: Dict[str, Any]) -> None:
    """
    Hauptverarbeitungsroutine:
    - Holt Prompt & Antwortkanal
    - Generiert adaptiven Kontext via Retriever/Compressor/Evaluator
    - Antwortet gezielt auf answer_key (request/response pattern)
    """
    prompt = job.get("prompt", "")
    answer_key = job.get("answer_key") or f"{CFG.answer_prefix}{job['id']}"
    LOG.info("Job %s ⮞ Kontext-Stage | Promptlen=%d", job["id"], len(prompt))
    context = _build_ctx(prompt, min_sufficient=True)
    prompt_with_ctx = f"{context}\n\n{prompt}" if context else prompt
    redis.push_json(answer_key, {"id": job["id"], "prompt": prompt_with_ctx, "context": context})
    PROM.inc()
    LOG.info("Job %s ✓ ctx=%d bytes (Antwort → %s)", job["id"], len(context.encode()), answer_key)

# ────────────── Main-Loop ──────────────
def main() -> None:
    # Warte bis Retriever signalisiert, dass der FAISS-Index geladen ist
    while not redis.client.get("llm:ctx:index_loaded"):
        LOG.info("waiting for FAISS index …")
        time.sleep(1)
    redis.client.set("llm:worker_ctx:ready", "1", ex=300)
    LOG.info("Listening on %s", CHAN_IN)

    def _grace(*_):
        LOG.info("SIGTERM → shutdown.")
        exit(0)

    signal.signal(signal.SIGTERM, _grace)

    for msg in redis.iter_pubsub(CHAN_IN):
        try:
            _handle(msg)
        except Exception:          # robust gegen alle Fehler
            LOG.exception("Unhandled exception in ctx-worker")

if __name__ == "__main__":          # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        pass
#!/usr/bin/env python
"""
Context-Builder-Worker ░░ Modular RAG Pipeline ░░
─────────────────────────────────────────────────────────────
• Semantisch chunking-basierte Retrieval-Stage (FAISS + MiniLM)
• Suffizienz-Check des Kontextes via Mini-LLM (Phi-3)
• Adaptive Kompression (Bullets/Triples/Content-Type, LLM-fähig)
• Antwortet gezielt auf den übergebenen "answer_key"
• Setzt Heartbeat & Prometheus-Metrics für Monitoring
©2025  v1.0
"""

from __future__ import annotations

import logging
import logging.config
import os
import signal
import time
from pathlib import Path
from typing import Any, Dict

import yaml

from api_clients.redis_helper import RedisHelper
from orchestrator.settings import CFG
from worker.prom_metrics import init_prometheus
from worker.context_builder.retriever.retriever import Retriever
from worker.context_builder.compressor.compressor import TokenCompressor
from worker.context_builder.evaluator.sufficient_evaluator import is_context_sufficient

# ────────────── Logging ──────────────
ROOT = Path(__file__).resolve().parents[2]
os.chdir(ROOT)
logging.config.dictConfig(yaml.safe_load((ROOT / "logging.yml").read_text()))
LOG = logging.getLogger("worker.context")

# ────────── Channels / Consts ────────
CHAN_IN = CFG.job_channel_ctx or "llm:jobs_ctx"
CHAN_OUT = CFG.job_channel_small or "llm:jobs_small"
CTX_BYTES = CFG.ctx_limit_bytes

redis = RedisHelper(CFG.redis_url)
PROM = init_prometheus("ctx", 9199)

# Modular Init (warm-cache)
_RETR = Retriever(top_k=CFG.retriever_top_k)
# NEU: Adaptive/Content-Aware Kompression, default "adaptive" mode
_COMP = TokenCompressor(
    max_bytes=CTX_BYTES,
    mode="adaptive",           # "adaptive" erkennt Text/Code und wählt automatisch die beste Strategie
    content_type="auto"        # automatische Content-Type-Erkennung
)

# ────────────── Helper: Dynamische Kontext-Generierung ──────────────
def _build_ctx(query: str, min_sufficient: bool = True, answer_llm=True) -> str:
    """
    Nutzt Retriever & TokenCompressor, prüft via LLM-Suffizienz-Evaluator,
    holt ggf. mehr Chunks, falls Kontext laut Mini-LLM nicht reicht.
    """
    k = CFG.retriever_top_k
    chunks = _RETR.query(query, k=k)
    summary = _COMP.compress(chunks)
    # Suffizienz-Check via LLM (Phi-3) – nur wenn aktiviert
    if min_sufficient and answer_llm:
        try:
            if not is_context_sufficient(query, summary):
                LOG.info("Kontext nicht ausreichend – hole mehr Chunks…")
                chunks = _RETR.query(query, k=k*2)
                summary = _COMP.compress(chunks)
        except Exception as exc:
            LOG.warning("Suffizienz-Prüfung fehlgeschlagen (%s) – nutze Kontext wie er ist.", exc)
    return summary

# ────────────── Core Handler ──────────────
def _handle(job: Dict[str, Any]) -> None:
    """
    Hauptverarbeitungsroutine:
    - Holt Prompt & Antwortkanal
    - Generiert adaptiven Kontext via Retriever/Compressor/Evaluator
    - Antwortet gezielt auf answer_key (request/response pattern)
    """
    prompt = job.get("prompt", "")
    answer_key = job.get("answer_key") or f"{CFG.answer_prefix}{job['id']}"
    LOG.info("Job %s ⮞ Kontext-Stage | Promptlen=%d", job["id"], len(prompt))
    context = _build_ctx(prompt, min_sufficient=True)
    prompt_with_ctx = f"{context}\n\n{prompt}" if context else prompt
    redis.push_json(answer_key, {"id": job["id"], "prompt": prompt_with_ctx, "context": context})
    PROM.inc()
    LOG.info("Job %s ✓ ctx=%d bytes (Antwort → %s)", job["id"], len(context.encode()), answer_key)

# ────────────── Main-Loop ──────────────
def main() -> None:
    # Warte bis Retriever signalisiert, dass der FAISS-Index geladen ist
    while not redis.client.get("llm:ctx:index_loaded"):
        LOG.info("waiting for FAISS index …")
        time.sleep(1)
    redis.client.set("llm:worker_ctx:ready", "1", ex=300)
    LOG.info("Listening on %s", CHAN_IN)

    def _grace(*_):
        LOG.info("SIGTERM → shutdown.")
        exit(0)

    signal.signal(signal.SIGTERM, _grace)

    for msg in redis.iter_pubsub(CHAN_IN):
        try:
            _handle(msg)
        except Exception:
            LOG.exception("Unhandled exception in ctx-worker")

if __name__ == "__main__":  # pragma: no cover
    try:
        main()
    except KeyboardInterrupt:
        pass
