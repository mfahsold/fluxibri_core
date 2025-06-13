"""Self-learning retrieval optimizer (Alpha Evolve prototype).

This module collects query/response pairs and adjusts retrieval
parameters over time. It is intentionally lightweight and
can be extended with more sophisticated strategies.
"""

from __future__ import annotations

from pathlib import Path
import json
from typing import Any, List

import redis
from sentence_transformers import CrossEncoder

from fluxibri.retriever.builder import get_retriever
from fluxibri.common.settings import Settings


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
        """Search via the underlying retriever and record feedback.

        The method calls :func:`get_retriever` and adjusts ``top_k`` based on
        the previous hit rate. The result is stored together with the query in
        the log so that ``suggest_top_k`` can react on the next call.
        """
        retriever = get_retriever()
        results = retriever.search(query, top_k=self.suggest_top_k())
        self.record_feedback(query, results)
        return results

    def evaluate_results(
        self,
        query: str,
        results: list[Any],
        *,
        job_id: str | None = None,
        threshold: float = 0.5,
    ) -> float:
        """Return an average relevance score and trigger a rerun if needed."""

        if not hasattr(self, "_ranker"):
            cfg = Settings()
            self._ranker = CrossEncoder(cfg.RANKER_MODEL_NAME, device="cpu")

        pairs = []
        for d in results:
            text = getattr(d, "text", getattr(getattr(d, "node", None), "text", str(d)))
            pairs.append([query, text])

        if not pairs:
            avg_score = 0.0
        else:
            scores = self._ranker.predict(pairs)
            avg_score = float(sum(scores) / len(scores))

        if avg_score < threshold and job_id:
            self._request_backchannel(query, job_id)

        return avg_score

    def _request_backchannel(self, query: str, job_id: str) -> None:
        cfg = Settings()
        client = redis.Redis(host=cfg.REDIS_HOST, port=cfg.REDIS_PORT, decode_responses=True)
        payload = {"job_id": job_id, "query_text": query, "top_k": self.suggest_top_k()}
        client.publish("backchannel.requests", json.dumps(payload))

    def rate_candidate(self, name: str, query: str | None = None) -> float:
        """Return a score for ``name`` using the CrossEncoder ranker."""

        if not hasattr(self, "_ranker"):
            cfg = Settings()
            self._ranker = CrossEncoder(cfg.RANKER_MODEL_NAME, device="cpu")

        qry = query or "Rate how distinct and clear this project name is"
        try:
            score = float(self._ranker.predict([[qry, name]])[0])
        except Exception:  # pragma: no cover - runtime safety
            score = 0.0
        self.logs.append({"candidate": name, "score": score})
        self.storage.write_text(json.dumps(self.logs))
        return score
