"""Run the Alpha Evolve name planner on existing marketing ideas."""

from __future__ import annotations

from llm_local import init_logging_and_metrics
from llm_local.alpha_evolve import AlphaEvolveNamePlanner
from llm_local.workshop import load_candidate_names


def main() -> None:
    init_logging_and_metrics()
    planner = AlphaEvolveNamePlanner()
    seeds = load_candidate_names()[:3]
    names = planner.evolve(seeds, rounds=2)
    print("\n".join(names))


if __name__ == "__main__":
    main()
