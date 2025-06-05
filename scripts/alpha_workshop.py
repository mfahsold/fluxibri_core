"""Wrapper running the naming workshop with Alpha Evolve feedback."""

from __future__ import annotations

from llm_local import init_logging_and_metrics
from llm_local.alpha_evolve import AlphaEvolveLearner
from llm_local.workshop import run_simple_workshop


def main() -> None:
    init_logging_and_metrics()
    learner = AlphaEvolveLearner()
    run_simple_workshop(learner=learner)


if __name__ == "__main__":
    main()
