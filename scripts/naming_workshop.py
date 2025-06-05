"""Wrapper script for the workshop helpers."""

from __future__ import annotations

from llm_local import init_logging_and_metrics
from llm_local.workshop import run_simple_workshop

if __name__ == "__main__":
    init_logging_and_metrics()
    run_simple_workshop()
