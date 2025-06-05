import multiprocessing as mp
import os
import signal
import time

import pytest

try:
    import psutil
except Exception:  # pragma: no cover - optional dependency
    psutil = None

from llm_local.__main__ import _run_dev_up


@pytest.mark.skipif(psutil is None, reason="psutil not installed")
def test_run_dev_up_subprocess(monkeypatch, free_port):
    monkeypatch.setenv("REDIS_PORT", str(free_port))

    proc = mp.Process(target=_run_dev_up)
    proc.start()
    try:
        time.sleep(2)
        children = [c for c in psutil.Process(proc.pid).children() if c.is_running()]
        assert len(children) == 4
    finally:
        proc.send_signal(signal.SIGINT)
        proc.join(timeout=5)
    assert not proc.is_alive()
