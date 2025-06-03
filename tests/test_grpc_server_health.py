# tests/orchestrator/test_grpc_server_health.py

import socket
import time
import pytest
import multiprocessing as mp

from llm_local.orchestrator.grpc_server import run_server

def test_grpc_server_reachable(free_port):
    """
    Prüft, dass der gRPC-Server auf einem freien Port bindet und erreichbar ist.
    """
    def _start_server(host, port):
        run_server(host=host, port=port)

    port = free_port
    p = mp.Process(target=_start_server, kwargs={"host": "127.0.0.1", "port": port})
    p.start()

    # Warte kurz, bis der Server bindet
    deadline = time.time() + 5.0
    while time.time() < deadline:
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=0.1):
                break
        except (ConnectionRefusedError, OSError):
            time.sleep(0.05)
    else:
        p.terminate()
        pytest.fail(f"gRPC-Server nicht erreichbar auf Port {port} nach Timeout.")

    p.terminate()
    p.join()
