#!/usr/bin/env python
"""Wrapper running the naming workshop with Alpha Evolve feedback."""

from __future__ import annotations

from fluxibri import init_logging_and_metrics
from fluxibri.alpha_evolve import AlphaEvolveLearner
from fluxibri.workshop import run_simple_workshop, WorkshopGame


def main() -> None:
    init_logging_and_metrics()
    learner = AlphaEvolveLearner()
    game = WorkshopGame()
    run_simple_workshop(learner=learner, game=game)


if __name__ == "__main__":
    main()
