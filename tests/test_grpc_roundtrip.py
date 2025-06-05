import importlib
import types
import fakeredis
import redis
import grpc

from tests.conftest import bg_process

from fluxibri.orchestrator.grpc_server import run_server
from fluxibri import init_logging_and_metrics
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc, service_impl


def test_grpc_roundtrip_fakeredis(monkeypatch, free_port):
    server = fakeredis.FakeServer()
    fake_client = fakeredis.FakeRedis(server=server, decode_responses=True)
    monkeypatch.setattr(
        redis,
        "Redis",
        lambda *a, **kw: fakeredis.FakeRedis(server=server, decode_responses=True),
    )

    worker_small = importlib.reload(
        importlib.import_module("fluxibri.llm_service.worker_small")
    )
    monkeypatch.setattr(
        worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False
    )

    job_id = "jobtest"
    monkeypatch.setattr(
        service_impl.uuid, "uuid4", lambda: types.SimpleNamespace(hex=job_id)
    )

    host = "127.0.0.1"
    port = free_port

    init_logging_and_metrics()
    with bg_process(run_server, host=host, port=port), bg_process(
        worker_small.worker_small_main
    ):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = grpc_api_pb2_grpc.LLMServiceStub(channel)
        req = grpc_api_pb2.GenerateRequest(prompt="hi")
        responses = list(stub.GenerateStream(req))

    assert responses[-1].eos is True
    assert fake_client.get(f"result:{job_id}") is not None
