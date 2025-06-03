# tests/test_orchestrator_health.py

import socket
import time
import multiprocessing as mp

import pytest
import grpc

from llm_local.orchestrator.grpc_server import run_server

@pytest.fixture(scope="module")
def free_port():
    """
    Hole einen freien TCP-Port vom OS.
    """
    import contextlib
    with contextlib.closing(socket.socket(socket.AF_INET, socket.SOCK_STREAM)) as s:
        s.bind(("", 0))
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        return s.getsockname()[1]

def test_grpc_server_reachable(free_port):
    """
    Prüft, dass der gRPC-Server auf einem freien Port bindet und erreichbar ist.
    """

    # Starte run_server direkt im Background-Process; args geben Host/Port weiter
    p = mp.Process(target=run_server, kwargs={"host": "127.0.0.1", "port": free_port})
    p.start()

    # Warte kurz, bis der Server bindet
    deadline = time.time() + 5.0
    while time.time() < deadline:
        try:
            with socket.create_connection(("127.0.0.1", free_port), timeout=0.1):
                break
        except (ConnectionRefusedError, OSError):
            time.sleep(0.05)
    else:
        p.terminate()
        pytest.fail(f"gRPC-Server nicht erreichbar auf Port {free_port} nach Timeout.")

    # Wenn wir hier ankamen, ist der Port erreichbar
    channel = grpc.insecure_channel(f"127.0.0.1:{free_port}")
    # Check, ob Channel sich verbindet (maximal 2 Sekunden warten)
    try:
        grpc.channel_ready_future(channel).result(timeout=2)
    except grpc.FutureTimeoutError:
        pytest.fail("gRPC-Server hat keine Verbindung zugelassen.")
    finally:
        p.terminate()
        p.join()
