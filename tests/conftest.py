# tests/conftest.py

import os
from pathlib import Path
import socket
import time
import contextlib
import multiprocessing as mp
import subprocess

import pytest
import redis

USE_FAKE_REDIS = os.environ.get("USE_FAKE_REDIS", "").lower() == "true"

TEST_REDIS_CONF = Path(__file__).resolve().parent / "redis_no_persist.conf"


# Stelle sicher, dass die Redis-Verzeichnisse existieren
@pytest.fixture(scope="session", autouse=True)
def ensure_redis_dirs():
    """Create Redis data and log dirs in the repo root regardless of cwd."""
    base = Path(__file__).resolve().parent.parent
    data_dir = base / "redis_data"
    log_dir = base / "logs" / "redis"
    data_dir.mkdir(parents=True, exist_ok=True)
    log_dir.mkdir(parents=True, exist_ok=True)
    data_dir.chmod(0o777)
    log_dir.chmod(0o777)

@pytest.fixture(scope="session", autouse=True)
def hypothesis_tmpdir(tmp_path_factory, monkeypatch):
    """Store Hypothesis examples in a temporary location."""
    tmp_dir = tmp_path_factory.mktemp("hypothesis")
    monkeypatch.setenv("HYPOTHESIS_STORAGE_DIRECTORY", str(tmp_dir))
    
# Fixture: starte bei Bedarf einen lokalen Redis-Server
@pytest.fixture(scope="session")
def redis_server():
    """Startet einen lokalen Redis-Server, falls keiner erreichbar ist.

    Ist der Standard-Port belegt, wird ein zufälliger freier Port gewählt.
    Die Portnummer wird in ``REDIS_PORT`` gespeichert, sodass nachfolgende
    Komponenten denselben Redis nutzen."""

    proc: subprocess.Popen | None = None
    port_used: int | None = None

    def _start() -> subprocess.Popen | None:
        nonlocal proc, port_used
        if proc is not None:
            return proc

        port_used = int(os.environ.get("REDIS_PORT", "6379"))
        # Ist der Port belegt, wähle einen zufälligen freien.
        with contextlib.closing(socket.socket(socket.AF_INET, socket.SOCK_STREAM)) as s:
            try:
                s.bind(("127.0.0.1", port_used))
                s.close()
            except OSError:
                with contextlib.closing(
                    socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                ) as tmp:
                    tmp.bind(("", 0))
                    port_used = tmp.getsockname()[1]

        try:
            log_path = os.path.join("/tmp", f"redis_{port_used}.log")
            proc = subprocess.Popen(
                [
                    "redis-server",
                    str(TEST_REDIS_CONF),
                    "--logfile",
                    log_path,
                    "--port",
                    str(port_used),
                ]
            )
        except FileNotFoundError:
            return None

        os.environ["REDIS_PORT"] = str(port_used)
        os.environ["REDIS_HOST"] = "127.0.0.1"

        client = redis.Redis(host="127.0.0.1", port=port_used, decode_responses=True)
        deadline = time.time() + 5
        while time.time() < deadline:
            try:
                client.ping()
                return proc
            except redis.ConnectionError:
                time.sleep(0.1)
        proc.terminate()
        proc.wait()
        proc = None
        return None

    yield _start

    if proc:
        proc.terminate()
        proc.wait()


# 1) Fixture: Redis-Client
@pytest.fixture(scope="session")
def running_redis(redis_server):
    """Redis-Client oder Fakeredis für Tests bereitstellen."""
    if USE_FAKE_REDIS:
        import fakeredis

        server = fakeredis.FakeServer()
        client = fakeredis.FakeRedis(server=server, decode_responses=True)

        orig_redis = redis.Redis
        redis.Redis = lambda *a, **kw: fakeredis.FakeRedis(
            server=server, decode_responses=True
        )

        try:
            yield client
        finally:
            client.flushall()
            redis.Redis = orig_redis
        return

    port = int(os.environ.get("REDIS_PORT", "6379"))
    r = redis.Redis(
        host=os.environ.get("REDIS_HOST", "localhost"),
        port=port,
        decode_responses=True,
    )
    try:
        r.ping()
    except (redis.ConnectionError, redis.ResponseError):
        proc = redis_server()
        if proc is None:
            pytest.skip(
                "Redis nicht erreichbar und lokale Instanz konnte nicht gestartet werden."
            )
        port = int(os.environ.get("REDIS_PORT", "6379"))
        r = redis.Redis(host="127.0.0.1", port=port, decode_responses=True)
        try:
            r.ping()
        except (redis.ConnectionError, redis.ResponseError):
            pytest.skip("Lokaler Redis-Server konnte nicht gestartet werden.")

    yield r
    try:
        r.flushall()
    except Exception:
        pass


# 2) Fixture: Freien TCP-Port beschaffen
@pytest.fixture(scope="function")
def free_port() -> int:
    """
    Öffnet kurz einen Socket, bekommt vom OS einen freien Port,
    schließt den Socket wieder und gibt ihn zurück.
    """
    with contextlib.closing(socket.socket(socket.AF_INET, socket.SOCK_STREAM)) as s:
        s.bind(("", 0))
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        return s.getsockname()[1]


# 3) Helfer, um einen Hintergrundprozess zu starten und auf Port-Bereitschaft zu warten
@contextlib.contextmanager
def bg_process(target, host="127.0.0.1", port=None, wait_timeout=5.0):
    sig = None
    try:
        sig = __import__("inspect").signature(target)
    except (ValueError, TypeError):
        sig = None

    kwargs = {}
    if sig and "host" in sig.parameters and "port" in sig.parameters:
        if port is None:
            raise ValueError(
                "Port ist erforderlich, wenn target host,port-Parameter hat."
            )
        kwargs = {"host": host, "port": port}

    p = mp.Process(target=target, kwargs=kwargs)
    p.start()

    if port is not None:
        deadline = time.time() + wait_timeout
        while time.time() < deadline:
            if not p.is_alive():
                p.terminate()
                raise RuntimeError("Hintergrundprozess endete vor Port-Bereitschaft")
            try:
                with socket.create_connection((host, port), timeout=0.1):
                    break
            except (ConnectionRefusedError, OSError):
                time.sleep(0.05)
        else:
            p.terminate()
            raise RuntimeError(
                f"Service auf {host}:{port} nicht erreichbar nach {wait_timeout}s"
            )

    try:
        yield
    finally:
        p.terminate()
        p.join()


# 4) Fixture: gRPC-Stub für LLMService (modul-scope)
@pytest.fixture()
def grpc_stub(free_port):
    """
    Startet den gRPC-Server im Hintergrund und liefert den Stub zurück.
    """
    import grpc
    from llm_local.orchestrator.grpc_api_pb2_grpc import LLMServiceStub
    from llm_local.orchestrator.grpc_server import run_server

    port = free_port
    from llm_local import init_logging_and_metrics
    init_logging_and_metrics()
    with bg_process(run_server, host="127.0.0.1", port=port):
        channel = grpc.insecure_channel(f"localhost:{port}")
        try:
            grpc.channel_ready_future(channel).result(timeout=2)
        except grpc.FutureTimeoutError:
            pytest.skip("gRPC-Server konnte nicht gestartet werden.")
        yield LLMServiceStub(channel)

# 5) Fixture: Fake OpenAI backend
@pytest.fixture()
def fake_openai_module(monkeypatch):
    """Provide a fake openai module for offline tests."""
    import sys
    from tests import fake_openai

    monkeypatch.setitem(sys.modules, "openai", fake_openai)
    return fake_openai
