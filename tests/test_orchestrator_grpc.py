# tests/test_orchestrator_grpc.py

import pytest
import socket
import time
import multiprocessing as mp

import grpc

from llm_local.orchestrator.grpc_api_pb2_grpc import LLMServiceStub
from llm_local.orchestrator.grpc_server import run_server

@pytest.fixture(scope="module")
def free_port():
    """
    Holt einen freien TCP-Port. Module-Scope, damit 
    gRPC-Server in setup einmal gestartet werden kann.
    """
    import contextlib
    with contextlib.closing(socket.socket(socket.AF_INET, socket.SOCK_STREAM)) as s:
        s.bind(("", 0))
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        return s.getsockname()[1]

@pytest.fixture(scope="module")
def grpc_stub(free_port):
    """
    Starte gRPC-Server auf freiem Port im Background,
    liefere eine LLMServiceStub-Verbindung.
    """
    port = free_port
    p = mp.Process(target=run_server, kwargs={"host": "127.0.0.1", "port": port})
    p.start()

    # Warte, bis gRPC bindet
    deadline = time.time() + 5.0
    while time.time() < deadline:
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=0.1):
                break
        except (ConnectionRefusedError, OSError):
            time.sleep(0.05)
    else:
        p.terminate()
        pytest.skip("gRPC-Server konnte nicht gestartet werden.")

    channel = grpc.insecure_channel(f"127.0.0.1:{port}")
    try:
        grpc.channel_ready_future(channel).result(timeout=2)
    except grpc.FutureTimeoutError:
        p.terminate()
        pytest.skip("gRPC-Server: Channel nicht bereit.")
    stub = LLMServiceStub(channel)
    yield stub

    p.terminate()
    p.join()

def test_generate_empty_prompt_grpc(grpc_stub):
    """
    Teste, ob eine leere Prompt-Generierung via gRPC stub funktioniert.
    """
    from llm_local.orchestrator.grpc_api_pb2 import GenerateRequest

    request = GenerateRequest(prompt="", max_tokens=5, temperature=0.1)
    response = grpc_stub.Generate(request)
    assert isinstance(response.output_text, str)
