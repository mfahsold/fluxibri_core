"""Command line entry point for Fluxibri utilities.

The ``fluxibri`` console script exposes helpful commands for local development.
``dev-up`` starts Redis and both workers in one terminal and is the recommended
first step after ``poetry install``. Further options are documented in
``docs/guides/CLI_Quickstart.md``.
"""

import argparse
import asyncio

import subprocess
import sys
import time
import contextlib
import socket
import os
from pathlib import Path
import logging

import redis
from fluxibri.common.settings import Settings
from fluxibri import init_logging_and_metrics
from scripts import cleanup_env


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


def _wait_for_redis(
    proc: subprocess.Popen | None, host: str, port: int, timeout: float = 5.0
) -> None:
    """Poll ``redis`` until reachable or raise ``SystemExit`` on timeout."""

    client = redis.Redis(host=host, port=port, decode_responses=True)
    deadline = time.time() + timeout
    while True:
        if proc is not None and proc.poll() is not None:
            raise SystemExit("redis-server terminated unexpectedly")
        try:
            client.ping()
            logging.getLogger(__name__).info("[dev-up] Redis ready")
            return
        except redis.ConnectionError:
            if time.time() > deadline:
                if proc is not None:
                    proc.terminate()
                raise SystemExit("Redis not reachable on localhost") from None
            time.sleep(0.1)


def _run_dev_up(run_tests: bool = True) -> None:
    """Start Redis, orchestrator and worker processes locally.

    This helper mirrors what the CI does when running integration tests.  It
    starts four subprocesses and keeps the current process alive until one
    exits or the user aborts with Ctrl-C.

    1. ``redis-server`` using the binary from :class:`Settings`.
    2. The orchestrator's gRPC server.
    3. The small worker that consumes jobs from Redis.
    4. The big worker that handles larger prompts.

    A minimal supervision loop checks ``process.poll()`` so all children get
    terminated if one dies unexpectedly.
    """

    settings = Settings()

    # Ensure Redis data and log directories exist relative to project root
    base = Path(__file__).resolve().parent.parent
    (base / "redis_data").mkdir(parents=True, exist_ok=True)
    (base / "logs").mkdir(parents=True, exist_ok=True)
    (base / "logs" / "redis").mkdir(parents=True, exist_ok=True)

    env = os.environ.copy()

    tests_log = base / "logs" / "tests.log"
    if run_tests:
        if tests_log.exists():
            tests_log.unlink()
        logging.getLogger(__name__).info("[dev-up] running test suite ...")
        test_proc = subprocess.run(
            [sys.executable, "-m", "pytest", "-q"],
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            env=env,
        )
        tests_log.write_text(test_proc.stdout)
        if test_proc.stdout:
            summary = test_proc.stdout.splitlines()[-1]
            logging.getLogger(__name__).info("[dev-up] tests: %s", summary)
    redis_bin = settings.REDIS_SERVER_BIN

    prom_port = settings.PROM_PORT
    if not _is_port_free(prom_port):
        prom_port = _find_free_port()
    os.environ["PROM_PORT"] = str(prom_port)
    env["PROM_PORT"] = str(prom_port)
    logging.getLogger(__name__).info("[dev-up] Prometheus exporter on port %s", prom_port)
    processes: list[subprocess.Popen] = []

    redis_proc: subprocess.Popen | None = None
    if settings.REDIS_SKIP_START:
        logging.getLogger(__name__).info(
            "[dev-up] skipping redis-server startup; waiting for %s:%s",
            settings.REDIS_HOST,
            settings.REDIS_PORT,
        )
        _wait_for_redis(None, settings.REDIS_HOST, settings.REDIS_PORT)
    else:
        redis_args = [redis_bin]
        if settings.REDIS_CONF:
            if not os.path.exists(settings.REDIS_CONF):
                raise SystemExit(f"Redis config '{settings.REDIS_CONF}' not found")
            logging.getLogger(__name__).info("[dev-up] using redis config %s", settings.REDIS_CONF)
            redis_args.append(settings.REDIS_CONF)

        try:
            redis_proc = subprocess.Popen(redis_args, env=env)

        except FileNotFoundError as exc:  # pragma: no cover - redis missing
            raise SystemExit(
                f"Redis binary '{redis_bin}' not found. Install Redis or set REDIS_SERVER_BIN"
            ) from exc

        processes.append(redis_proc)
        _wait_for_redis(redis_proc, settings.REDIS_HOST, settings.REDIS_PORT)

    orchestrator_proc = subprocess.Popen([
        "go",
        "run",
        "./cmd/orchestrator",
    ], env=env)
    worker_small_proc = subprocess.Popen(
        [
            sys.executable,
            "-c",
            (
                "from fluxibri import init_logging_and_metrics;"
                "from fluxibri.llm_service.worker_small import worker_small_main as m;"
                "init_logging_and_metrics(); m()"
            ),
        ],
        env=env,
    )
    worker_big_proc = subprocess.Popen(
        [
            sys.executable,
            "-c",
            (
                "from fluxibri import init_logging_and_metrics;"
                "from fluxibri.llm_service.worker_big import worker_big_main as m;"
                "init_logging_and_metrics(); m()"
            ),
        ],
        env=env,
    )

    processes.extend([orchestrator_proc, worker_small_proc, worker_big_proc])
    logging.getLogger(__name__).info("[dev-up] running. Press Ctrl-C to stop.")
    try:
        while True:
            time.sleep(1)
            # exit if any sub process finished unexpectedly
            if any(proc.poll() is not None for proc in processes):
                break
    except KeyboardInterrupt:
        pass
    finally:
        for proc in processes:
            if proc.poll() is None:
                proc.terminate()


def main() -> None:
    """Command line entry point dispatching to utility commands."""

    parser = argparse.ArgumentParser("fluxibri")
    sub = parser.add_subparsers(dest="cmd")

    dev_parser = sub.add_parser("dev-up", help="Start Redis and worker processes")
    dev_parser.add_argument(
        "--skip-tests",
        action="store_true",
        help="skip running pytest on startup",
    )

    ws_parser = sub.add_parser("workshop", help="Run naming workshop demo")
    ws_parser.add_argument(
        "--stream",
        action="store_true",
        help="stream token-wise output instead of full replies",
    )

    run_parser = sub.add_parser("run", help="Send prompt via gRPC")
    run_parser.add_argument("prompt", nargs="?", help="prompt text")
    run_parser.add_argument(
        "--stream",
        action="store_true",
        help="stream token-wise output instead of waiting for the full reply",
    )
    run_parser.add_argument("--host", default="localhost", help="orchestrator host")
    run_parser.add_argument(
        "--port",
        type=int,
        default=Settings().ORCHESTRATOR_GRPC_PORT,
        help="orchestrator gRPC port",
    )

    agent_parser = sub.add_parser("agent", help="Run local agent with conversational memory")
    agent_parser.add_argument(
        "--conversation-id",
        required=True,
        help="identifier for the conversation context",
    )
    agent_parser.add_argument("prompt", help="prompt text")

    cleanup_parser = sub.add_parser("cleanup", help="Remove containers and prune Docker resources")
    cleanup_parser.add_argument(
        "--force",
        "-f",
        action="store_true",
        help="skip confirmation prompts",
    )
    cleanup_parser.add_argument(
        "--prune-volumes",
        action="store_true",
        help="also prune unused volumes",
    )

    args = parser.parse_args()

    if args.cmd == "dev-up":
        _run_dev_up(run_tests=not args.skip_tests)
    elif args.cmd == "workshop":

        from fluxibri.workshop import run_simple_workshop, run_stream_workshop

        if args.stream:
            asyncio.run(run_stream_workshop())
        else:
            run_simple_workshop()
    elif args.cmd == "run":
        import grpc
        from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc

        prompt = args.prompt or input("Prompt: ")
        channel = grpc.insecure_channel(f"{args.host}:{args.port}")
        stub = grpc_api_pb2_grpc.LLMServiceStub(channel)
        req = grpc_api_pb2.GenerateRequest(prompt=prompt)
        if args.stream:
            for resp in stub.GenerateStream(req):
                print(resp.output_text, end="", flush=True)
                if resp.eos:
                    break
            print()
        else:
            resp = stub.Generate(req)
            print(resp.output_text)
    elif args.cmd == "agent":
        from fluxibri.agent import generate_agent_response

        print(generate_agent_response(args.prompt, conversation_id=args.conversation_id))
    elif args.cmd == "cleanup":
        cleanup_args: list[str] = []
        if args.force:
            cleanup_args.append("--force")
        if args.prune_volumes:
            cleanup_args.append("--prune-volumes")
        cleanup_env.main(cleanup_args)
    else:
        parser.print_help()


if __name__ == "__main__":
    init_logging_and_metrics()
    main()
