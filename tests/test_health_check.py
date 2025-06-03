# tests/orchestrator/test_health_check.py

import grpc
import pytest
from grpc_health.v1 import health_pb2_grpc, health_pb2

from llm_local.orchestrator.grpc_server import run_server

def test_health_check(free_port):
    """
    Startet den gRPC-Server und ruft den Health-Check-Service ab.
    """
    import multiprocessing as mp
    import time

    def _start_svc(host, port):
        run_server(host=host, port=port)

    port = free_port
    p = mp.Process(target=_start_svc, kwargs={"host": "127.0.0.1", "port": port})
    p.start()

    # Warten, bis der Server bereit ist
    deadline = time.time() + 5.0
    while time.time() < deadline:
        try:
            ch = grpc.insecure_channel(f"127.0.0.1:{port}")
            stub = health_pb2_grpc.HealthStub(ch)
            resp = stub.Check(health_pb2.HealthCheckRequest(service=""), timeout=1)
            if resp.status == health_pb2.HealthCheckResponse.SERVING:
                break
        except grpc.RpcError:
            time.sleep(0.1)
    else:
        p.terminate()
        pytest.fail("Health-Check nicht erfolgreich innerhalb von 5 Sekunden.")

    p.terminate()
    p.join()
