import argparse
from llm_local.common.settings import Settings
import subprocess
import sys
import time


def _run_dev_up() -> None:
    """Start Redis, orchestrator and worker processes locally."""
    redis_bin = Settings().REDIS_SERVER_BIN
    try:
        processes = [
            subprocess.Popen([redis_bin]),
            subprocess.Popen([sys.executable, "-m", "llm_local.orchestrator.grpc_server"]),
            subprocess.Popen([sys.executable, "-m", "llm_local.llm_service.worker_small"]),
            # Platzhalter für künftigen Big-Worker
            subprocess.Popen([sys.executable, "-m", "llm_local.llm_service.worker_big"]),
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
    args = parser.parse_args()

    if args.cmd == "dev-up":
        _run_dev_up()
    else:
        parser.print_help()


if __name__ == "__main__":
    main()
