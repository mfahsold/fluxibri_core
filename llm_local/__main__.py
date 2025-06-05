import argparse
import asyncio

import subprocess
import sys
import time
from llm_local.common.settings import Settings
from llm_local import init_logging_and_metrics





def _run_dev_up() -> None:
    """Start Redis, orchestrator and worker processes locally.

    This helper mirrors what the CI does when running integration tests. It
    starts three subprocesses and keeps the current process alive until one
    exits or the user aborts with Ctrl-C.
    1. ``redis-server`` using the binary from :class:`Settings`.
    2. The orchestrator's gRPC server.
    3. The small worker that consumes jobs from Redis.
    A minimal supervision loop checks ``process.poll()`` so all children get
    terminated if one dies unexpectedly.
    """

    redis_bin = Settings().REDIS_SERVER_BIN
    try:
        processes = [
            subprocess.Popen([redis_bin]),
            subprocess.Popen(
                [sys.executable, "-m", "llm_local.orchestrator.grpc_server"]
            ),
            subprocess.Popen(
                [sys.executable, "-m", "llm_local.llm_service.worker_small"]
            ),
            # Platzhalter für künftigen Big-Worker
            subprocess.Popen(
                [sys.executable, "-m", "llm_local.llm_service.worker_big"]
            ),
        ]
    except FileNotFoundError as exc:
        raise SystemExit(
            f"Redis binary '{redis_bin}' not found. Install Redis or set REDIS_SERVER_BIN"
        ) from exc
    print("[dev-up] running. Press Ctrl-C to stop.")
    try:
        while True:
            time.sleep(1)
            # exit if any sub process finished unexpectedly
            if any(p.poll() is not None for p in processes):
                break
    except KeyboardInterrupt:
        pass
    finally:
        for p in processes:
            if p.poll() is None:
                p.terminate()


def main() -> None:
    parser = argparse.ArgumentParser("llm_local")
    sub = parser.add_subparsers(dest="cmd")

    sub.add_parser("dev-up", help="Start Redis and worker processes")

    ws_parser = sub.add_parser("workshop", help="Run naming workshop demo")
    ws_parser.add_argument(
        "--stream",
        action="store_true",
        help="stream token-wise output instead of full replies",
    )


    args = parser.parse_args()

    if args.cmd == "dev-up":
        _run_dev_up()
    elif args.cmd == "workshop":

        from llm_local.workshop import run_simple_workshop, run_stream_workshop

        if args.stream:
            asyncio.run(run_stream_workshop())
        else:
            run_simple_workshop()

    else:
        parser.print_help()


if __name__ == "__main__":
    init_logging_and_metrics()
    main()
