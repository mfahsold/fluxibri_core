import argparse
import asyncio

import subprocess
import sys
import time
import contextlib
import socket
import os
import redis
from llm_local.common.settings import Settings
from llm_local import init_logging_and_metrics



def _is_port_free(port: int) -> bool:
    """Return True if ``port`` can be bound, False otherwise."""
    with contextlib.closing(socket.socket(socket.AF_INET, socket.SOCK_STREAM)) as s:
        try:
            s.bind(("", port))
        except OSError:
            return False
        return True


def _find_free_port() -> int:
    """Return an available TCP port assigned by the OS."""
    with contextlib.closing(socket.socket(socket.AF_INET, socket.SOCK_STREAM)) as s:
        s.bind(("", 0))
        return s.getsockname()[1]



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

    settings = Settings()
    redis_bin = settings.REDIS_SERVER_BIN

    prom_port = settings.PROM_PORT
    if not _is_port_free(prom_port):
        prom_port = _find_free_port()
    os.environ["PROM_PORT"] = str(prom_port)
    print(f"[dev-up] Prometheus exporter on port {prom_port}")

    env = os.environ.copy()
    try:

        processes = [subprocess.Popen([redis_bin], env=env)]
        client = redis.Redis(host=settings.REDIS_HOST, port=settings.REDIS_PORT)
        for _ in range(20):
            try:
                if client.ping():
                    print("[dev-up] Redis ready")
                    break
            except Exception:
                time.sleep(0.2)
        else:
            for p in processes:
                p.terminate()
            raise SystemExit("Redis did not become ready")

        processes += [
            subprocess.Popen([sys.executable, "-m", "llm_local.orchestrator"], env=env),

        processes = [
            subprocess.Popen([redis_bin], env=env),
            subprocess.Popen([
                "python",
                "-m",
                "llm_local.orchestrator",
            ], env=env),

            subprocess.Popen(
                [
                    sys.executable,
                    "-c",
                    (

                        "from llm_local import init_logging_and_metrics;"
                        "from llm_local.llm_service.worker_small "
                        "import worker_small_main as m;"
                        "init_logging_and_metrics(); m()"
                    ),
                ],
                env=env,
            ),
            subprocess.Popen(
                [
                    sys.executable,
                    "-c",
                    (

                        "from llm_local import init_logging_and_metrics;"
                        "from llm_local.llm_service.worker_big "
                        "import worker_big_main as m;"

                        "init_logging_and_metrics(); m()"
                    ),
                ],
                env=env,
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
