"""Wrapper script for the streaming workshop demo."""

from __future__ import annotations

import asyncio

from llm_local import init_logging_and_metrics
from llm_local.workshop import run_stream_workshop

if __name__ == "__main__":
    init_logging_and_metrics()
    asyncio.run(run_stream_workshop())
