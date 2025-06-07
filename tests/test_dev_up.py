import multiprocessing as mp
import time
import subprocess

import pytest

try:
    import psutil
except Exception:  # pragma: no cover - optional dependency
    psutil = None

from fluxibri.__main__ import _run_dev_up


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
        proc.terminate()
        proc.join(timeout=5)
    assert not proc.is_alive()


def test_run_dev_up_skip_tests(monkeypatch):
    """``_run_dev_up`` should not invoke ``subprocess.run`` when ``run_tests=False``."""

    calls = []

    def fake_run(*args, **kwargs):
        calls.append(args)
        return subprocess.CompletedProcess(args=args, returncode=0)

    class DummyProc:
        def poll(self):
            return 0

        def terminate(self):
            pass

    monkeypatch.setattr("fluxibri.__main__.subprocess.run", fake_run)
    monkeypatch.setattr("fluxibri.__main__.subprocess.Popen", lambda *a, **kw: DummyProc())
    monkeypatch.setattr("fluxibri.__main__._wait_for_redis", lambda *a, **kw: None)
    monkeypatch.setattr("fluxibri.__main__.time.sleep", lambda *_a, **_kw: None)

    _run_dev_up(run_tests=False)

    assert calls == []
