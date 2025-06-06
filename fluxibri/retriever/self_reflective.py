# fluxibri/retriever/self_reflective.py
"""Self-reflective retriever applying a simple quality check."""
from __future__ import annotations

import logging
from pathlib import Path
from typing import Any, Iterable, Tuple


class SelfReflectiveRetriever:
    """Wrap another retriever and evaluate its results."""

    def __init__(
        self,
        base,
        *,
        threshold: float = 0.5,
        log_file: str = "logs/alpha_evolve.log",
    ) -> None:
        self.base = base
        self.threshold = threshold
        self._log = logging.getLogger("alpha_evolve")
        if not self._log.handlers:
            Path(log_file).parent.mkdir(exist_ok=True)
            handler = logging.FileHandler(log_file)
            handler.setFormatter(logging.Formatter("[%(asctime)s] %(message)s"))
            self._log.addHandler(handler)
            self._log.setLevel(logging.INFO)

    def _score(self, snippet: Any) -> float:
        """Return a simple heuristic score for ``snippet``."""
        if hasattr(snippet, "score"):
            try:
                return float(snippet.score)
            except Exception:  # pragma: no cover - defensive
                pass
        text = getattr(snippet, "text", getattr(getattr(snippet, "node", None), "text", ""))
        return min(len(text) / 1000.0, 1.0)

    def _evaluate(self, results: Iterable[Any]) -> Tuple[list[Any], float]:
        scored = [(r, self._score(r)) for r in results]
        avg = sum(s for _, s in scored) / len(scored) if scored else 0.0
        return [r for r, _ in scored], avg

    def search(self, query: str, top_k: int = 5) -> list[Any]:
        """Return results, optionally performing a second pass."""
        first = self.base._search(query, top_k=top_k)
        res, avg = self._evaluate(first)
        self._log.info("query=%s score=%.2f", query, avg)
        if avg < self.threshold:
            second = self.base._search(query, top_k=top_k)
            res, avg = self._evaluate(second)
            self._log.info("query=%s second_score=%.2f", query, avg)
        return res
