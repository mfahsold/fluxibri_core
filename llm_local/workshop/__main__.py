"""Entry point for ``python -m llm_local.workshop``."""

from __future__ import annotations

import asyncio
import argparse

from llm_local import init_logging_and_metrics

from . import run_simple_workshop, run_stream_workshop


def main() -> None:
    init_logging_and_metrics()
    parser = argparse.ArgumentParser("llm_local.workshop")
    parser.add_argument(
        "--stream",
        action="store_true",
        help="stream token-wise output instead of full replies",
    )
    args = parser.parse_args()
    if args.stream:
        asyncio.run(run_stream_workshop())
    else:
        run_simple_workshop()


if __name__ == "__main__":
    main()
