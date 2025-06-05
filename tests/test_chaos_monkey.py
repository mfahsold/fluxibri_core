import multiprocessing as mp
import time

import pytest

try:
    import psutil
except Exception:  # pragma: no cover - optional dependency
    psutil = None

from scripts.chaos_monkey import kill_random_worker


def _supervisor(stop_evt, pid_queue):
    import subprocess
    import sys

    while not stop_evt.is_set():
        proc = subprocess.Popen([sys.executable, "scripts/worker_small_entrypoint.py"])
        pid_queue.put(proc.pid)
        while proc.poll() is None and not stop_evt.is_set():
            time.sleep(0.05)
        if stop_evt.is_set():
            proc.terminate()
            proc.wait()
            break


def test_chaos_monkey_restarts_worker(monkeypatch):
    if psutil is None:
        pytest.skip("psutil not installed")

    stop_evt = mp.Event()
    pid_queue = mp.Queue()
    sup = mp.Process(target=_supervisor, args=(stop_evt, pid_queue))
    sup.start()
    try:
        first_pid = pid_queue.get(timeout=2)
        time.sleep(0.2)
        kill_random_worker()
        second_pid = pid_queue.get(timeout=5)
        assert first_pid != second_pid
    finally:
        stop_evt.set()
        sup.join(timeout=5)
