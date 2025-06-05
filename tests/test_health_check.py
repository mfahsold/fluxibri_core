import grpc
from grpc_health.v1 import health_pb2, health_pb2_grpc

from llm_local.orchestrator.grpc_server import run_server
from llm_local import init_logging_and_metrics
from tests.conftest import bg_process

def test_grpc_health_check(free_port, running_redis):
    host = "127.0.0.1"
    port = free_port

    init_logging_and_metrics()
    with bg_process(run_server, host=host, port=port):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = health_pb2_grpc.HealthStub(channel)
        resp = stub.Check(health_pb2.HealthCheckRequest(service=""))
        assert resp.status == health_pb2.HealthCheckResponse.SERVING
        # Redis-Key sollte gesetzt werden
        assert running_redis.get("orc:alive") == "1"
