"""Self-learning retrieval optimizer (Alpha Evolve prototype).

This module collects query/response pairs and adjusts retrieval
parameters over time. It is intentionally lightweight and
can be extended with more sophisticated strategies.
"""

from __future__ import annotations

from pathlib import Path
import json
from typing import Any, Dict, List

from llm_local.retriever.builder import get_retriever
from llm_local.common.settings import Settings


class AlphaEvolveLearner:
    """Simple feedback-driven adjustment of retrieval settings.

    Inspired by Google's AlphaEvolve agent, each retrieval configuration
    keeps a ``score``. The learner always selects the highest scoring
    configuration and evolves new ones over time.
    """

    def __init__(self, storage_path: str | None = None) -> None:
        """Initialise learner with optional path for feedback logs."""

        cfg = Settings()
        self.storage = Path(storage_path or cfg.BASE_DIR / "alpha_evolve_logs.json")
        self.logs: List[dict[str, Any]] = []
        self.population: List[Dict[str, Any]] = [
            {"top_k": Settings().CTX_TOP_K, "score": 0}
        ]
        if self.storage.exists():
            try:
                data = json.loads(self.storage.read_text())
                self.logs = data.get("logs", [])
                self.population = data.get("population", self.population)
            except Exception:
                self.logs = []
                self.population = self.population

    def record_feedback(
        self, query: str, results: list[Any], strategy: Dict[str, Any]
    ) -> None:
        """Store feedback and update competence score."""
        entry = {"query": query, "hits": len(results), "top_k": strategy["top_k"]}
        self.logs.append(entry)
        strategy["score"] += len(results)
        if strategy["score"] >= 5 and len(self.population) < 3:
            new_top_k = min(10, strategy["top_k"] + 1)
            self.population.append({"top_k": new_top_k, "score": 0})
        self._persist_state()

    def _persist_state(self) -> None:
        self.storage.write_text(
            json.dumps({"logs": self.logs, "population": self.population})
        )

    def _select_strategy(self) -> Dict[str, Any]:
        return max(self.population, key=lambda s: s.get("score", 0))

    def suggest_top_k(self) -> int:
        return self._select_strategy()["top_k"]

    def search(self, query: str) -> list[Any]:
        """Search via underlying retriever and record feedback.

        Die Methode ruft :func:`get_retriever` auf und passt ``top_k`` anhand
        der bisherigen Trefferquote an.  Danach wird das Ergebnis zusammen mit
        der Anfrage im Log gespeichert, sodass ``suggest_top_k`` beim nächsten
        Aufruf darauf reagieren kann.
        """
        retriever = get_retriever()
        strategy = self._select_strategy()
        results = retriever.search(query, top_k=strategy["top_k"])
        self.record_feedback(query, results, strategy)
        return results
