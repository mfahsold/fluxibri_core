"""Kill a random worker process periodically for chaos testing."""

from __future__ import annotations

import argparse
import os
import random
import signal
import time
from typing import Iterable

try:
    import psutil
except Exception as exc:  # pragma: no cover - optional dependency
    raise SystemExit("psutil required for chaos_monkey") from exc


_WORKER_NAMES = ["worker_small_entrypoint.py", "worker_big_entrypoint.py"]


def _find_workers() -> list[psutil.Process]:
    workers: list[psutil.Process] = []
    for proc in psutil.process_iter(["pid", "cmdline"]):
        cmdline: Iterable[str] = proc.info.get("cmdline") or []
        if any(name in part for name in _WORKER_NAMES for part in cmdline):
            workers.append(proc)
    return workers


def kill_random_worker() -> int | None:
    """Kill one worker with SIGKILL and return its PID if found."""
    workers = _find_workers()
    if not workers:
        return None
    victim = random.choice(workers)
    os.kill(victim.pid, signal.SIGKILL)
    return victim.pid


def main() -> None:
    parser = argparse.ArgumentParser("chaos_monkey")
    parser.add_argument("--interval", type=float, default=60.0, help="delay between kills")
    parser.add_argument("--once", action="store_true", help="kill only once and exit")
    args = parser.parse_args()

    if args.once:
        pid = kill_random_worker()
        if pid:
            print(f"[chaos_monkey] killed worker {pid}")
        else:
            print("[chaos_monkey] no worker found")
        return

    while True:  # pragma: no cover - manual chaos mode
        pid = kill_random_worker()
        if pid:
            print(f"[chaos_monkey] killed worker {pid}")
        else:
            print("[chaos_monkey] no worker found")
        time.sleep(args.interval)


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
