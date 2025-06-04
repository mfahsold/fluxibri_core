import argparse
import subprocess
import sys
import time


def _run_dev_up() -> None:
    """Start Redis, orchestrator and worker_small locally."""
    processes = [
        subprocess.Popen(["redis-server"]),
        subprocess.Popen([sys.executable, "-m", "llm_local.orchestrator.grpc_server"]),
        subprocess.Popen([sys.executable, "-m", "llm_local.llm_service.worker_small"]),
    ]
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
