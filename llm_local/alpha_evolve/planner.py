"""Experimental name planner using Alpha Evolve heuristics."""

from __future__ import annotations

import random
from typing import Iterable, List

from .learner import AlphaEvolveLearner


class AlphaEvolveNamePlanner:
    """Generate new project names based on feedback logs."""

    def __init__(self, learner: AlphaEvolveLearner | None = None) -> None:
        self.learner = learner or AlphaEvolveLearner()

    def mutate(self, name: str) -> str:
        """Return a slightly modified name as a placeholder evolution step."""
        if len(name) < 4:
            return name + "X"
        pivot = len(name) // 2
        return name[:pivot] + random.choice("AEIOU") + name[pivot + 1 :]

    def evolve(self, seeds: Iterable[str], rounds: int = 1) -> List[str]:
        """Return a new set of candidate names after ``rounds`` mutations."""
        names = list(seeds)
        for _ in range(rounds):
            names = [self.mutate(n) for n in names]
            if self.learner:
                for name in names:
                    self.learner.record_feedback(name, [name])
        return names
