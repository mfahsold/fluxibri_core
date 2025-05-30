#!/usr/bin/env python
"""
Orchestrator–Bootstrap.

* ``python -m llm_local.orchestrator.core --version``  
  → zeigt Paketversion + Git-Hash.
* ohne Flag: verbindet zu Redis und startet gRPC-Server (blocking).
"""

from __future__ import annotations

import argparse
import logging
import os
import subprocess
from importlib.metadata import version

from redis import Redis

from .grpc_server import serve_grpc


def _git_hash() -> str:
    """liefert kurzen Git-Commit-Hash oder 'dev'."""
    try:
        return (
            subprocess.check_output(
                ["git", "rev-parse", "--short", "HEAD"],
                stderr=subprocess.DEVNULL,
                text=True,
            ).strip()
            or "dev"
        )
    except Exception:
        return "dev"


def main() -> None:
    p = argparse.ArgumentParser()
    p.add_argument("--version", action="store_true", help="print version & exit")
    p.add_argument(
        "--redis-url",
        default=os.getenv("REDIS_URL", "redis://localhost:6379/0"),
    )
    args = p.parse_args()

    if args.version:  # --- nur Banner ausgeben & beenden --------------------
        print(f"llm_local orchestrator {version('llm_local')} ({_git_hash()})")
        return

    # --- Produktiver Start ---------------------------------------------------
    logging.basicConfig(level=logging.INFO)
    redis = Redis.from_url(args.redis_url, decode_responses=False)
    logging.info("Connected to Redis – launching gRPC server …")
    serve_grpc(redis)                      # blockiert für immer


if __name__ == "__main__":
    main()
