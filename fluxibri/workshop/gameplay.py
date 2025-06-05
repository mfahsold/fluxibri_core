"""Simplistic game logic used in the workshop demos."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Dict, Iterable, Tuple


@dataclass
class WorkshopGame:
    """Track points for candidates and personas."""

    candidate_scores: Dict[str, int] = field(default_factory=dict)
    persona_scores: Dict[str, int] = field(default_factory=dict)

    def record_comment(self, persona: str, candidate: str, tokens: Iterable[str]) -> None:
        """Add token-based points for ``candidate`` and ``persona``."""
        t = len(list(tokens))
        self.candidate_scores[candidate] = self.candidate_scores.get(candidate, 0) + t
        self.persona_scores[persona] = self.persona_scores.get(persona, 0) + t

    def ranked_candidates(self) -> list[Tuple[str, int]]:
        """Return candidates sorted by score descending."""
        return sorted(self.candidate_scores.items(), key=lambda kv: kv[1], reverse=True)
