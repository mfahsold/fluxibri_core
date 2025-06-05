"""Self-learning retrieval optimizer (Alpha Evolve prototype).

This module collects query/response pairs and adjusts retrieval
parameters over time. It is intentionally lightweight and
can be extended with more sophisticated strategies.
"""

from __future__ import annotations

from pathlib import Path
import json
from typing import List, Any

from llm_local.retriever.builder import get_retriever
from llm_local.common.settings import Settings


class AlphaEvolveLearner:
    """Simple feedback-driven adjustment of retrieval settings."""

    def __init__(self, storage_path: str | None = None) -> None:
        """Initialise learner with optional path for feedback logs."""

        cfg = Settings()
        self.storage = Path(storage_path or cfg.BASE_DIR / "alpha_evolve_logs.json")
        self.logs: List[dict[str, Any]] = []
        if self.storage.exists():
            try:
                self.logs = json.loads(self.storage.read_text())
            except Exception:
                self.logs = []

    def record_feedback(self, query: str, results: list[Any]) -> None:
        """Store a query and its retrieval results for later analysis."""
        entry = {"query": query, "hits": len(results)}
        self.logs.append(entry)
        self.storage.write_text(json.dumps(self.logs))

    def suggest_top_k(self) -> int:
        """Return an adjusted ``top_k`` based on accumulated feedback."""
        if not self.logs:
            return Settings().CTX_TOP_K
        avg = sum(e["hits"] for e in self.logs) / len(self.logs)
        return max(1, round(avg))

    def search(self, query: str) -> list[Any]:
        """Search via underlying retriever and record feedback.

        Die Methode ruft :func:`get_retriever` auf und passt ``top_k`` anhand
        der bisherigen Trefferquote an.  Danach wird das Ergebnis zusammen mit
        der Anfrage im Log gespeichert, sodass ``suggest_top_k`` beim nächsten
        Aufruf darauf reagieren kann.
        """
        retriever = get_retriever()
        results = retriever.search(query, top_k=self.suggest_top_k())
        self.record_feedback(query, results)
        return results
