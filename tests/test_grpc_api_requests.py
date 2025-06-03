# tests/orchestrator/test_grpc_api_requests.py

import pytest
import grpc

from llm_local.orchestrator.grpc_api_pb2 import QueryRequest
from llm_local.orchestrator.grpc_api_pb2_grpc import OrchestratorStub, add_OrchestratorServicer_to_server
from llm_local.orchestrator.service_impl import LLMServiceImpl
from llm_local.orchestrator.grpc_server import run_server

def test_grpc_api_ask_returns_dummy(free_port):
    """
    Prüft, dass eine gRPC-Ask-Anfrage an den Dummy-Server eine
    Dummy-Antwort zurückgibt (Uppercase des query_text).
    """
    # 1) eigenen Orchestrator-Servicer mit Dummy-Logic registrieren
    #    LLMServiceImpl ist stub, für Orchestrator brauchen wir eine einfache Implementierung:
    class DummyOrchestratorServicer:
        def Ask(self, request, context):
            # Uppercase-Verhalten simulieren
            from llm_local.orchestrator.grpc_api_pb2 import QueryResponse
            return QueryResponse(answer_text=request.query_text.upper(), retrieved_docs=[])

    # 2) gRPC-Server in Background starten
    server = grpc.server(mp=futures.ThreadPoolExecutor(max_workers=1))
    add_OrchestratorServicer_to_server(DummyOrchestratorServicer(), server)
    listen_addr = f"127.0.0.1:{free_port}"
    server.add_insecure_port(listen_addr)
    server.start()

    # 3) Client stub erzeugen
    channel = grpc.insecure_channel(listen_addr)
    stub = OrchestratorStub(channel)
    # 4) Anfrage schicken
    req = QueryRequest(session_id="1", query_text="ping", top_k=3)
    resp = stub.Ask(req, timeout=5.0)
    assert resp.answer_text == "PING"
    server.stop(0)
