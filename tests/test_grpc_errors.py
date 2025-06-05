import time
import grpc
import pytest
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc
from llm_local.orchestrator import service_impl
from llm_local.orchestrator.grpc_server import run_server
from llm_local import init_logging_and_metrics
from tests.conftest import bg_process


def test_unavailable_server(free_port):
    """Calling a port without server should raise UNAVAILABLE."""
    channel = grpc.insecure_channel(f"127.0.0.1:{free_port}")
    stub = grpc_api_pb2_grpc.LLMServiceStub(channel)
    with pytest.raises(grpc.RpcError) as exc:
        stub.Generate(grpc_api_pb2.GenerateRequest(prompt="hi"), timeout=0.2)
    assert exc.value.code() in {grpc.StatusCode.UNAVAILABLE, grpc.StatusCode.DEADLINE_EXCEEDED}


def test_call_cancelled(monkeypatch, free_port):
    """Client cancels RPC before server responds.

    ``grpc.FutureCancelledError`` is raised instead of a generic ``RpcError``
    when calling ``Future.result`` on a cancelled RPC.
    """
    def slow_generate(self, request, context=None):
        time.sleep(1)
        return grpc_api_pb2.GenerateResponse(output_text="hi", eos=True)

    monkeypatch.setattr(service_impl.LLMServiceImpl, "Generate", slow_generate)

    host = "127.0.0.1"
    port = free_port
    init_logging_and_metrics()
    with bg_process(run_server, host=host, port=port):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = grpc_api_pb2_grpc.LLMServiceStub(channel)
        call = stub.Generate.future(grpc_api_pb2.GenerateRequest(prompt="hi"))
        time.sleep(0.1)
        call.cancel()
        with pytest.raises(grpc.FutureCancelledError):
            call.result()


def test_parallel_call_cancellation(monkeypatch, free_port):
    """Multiple clients cancelling RPCs in parallel should not raise race errors."""

    def slow_generate(self, request, context=None):
        time.sleep(0.5)
        return grpc_api_pb2.GenerateResponse(output_text="hi", eos=True)

    monkeypatch.setattr(service_impl.LLMServiceImpl, "Generate", slow_generate)

    host = "127.0.0.1"
    port = free_port

    with bg_process(run_server, host=host, port=port):
        channel = grpc.insecure_channel(f"{host}:{port}")
        stub = grpc_api_pb2_grpc.LLMServiceStub(channel)

        def worker():
            call = stub.Generate.future(grpc_api_pb2.GenerateRequest(prompt="hi"))
            time.sleep(0.1)
            call.cancel()
            with pytest.raises(grpc.FutureCancelledError):
                call.result()

        threads = [__import__("threading").Thread(target=worker) for _ in range(3)]
        for t in threads:
            t.start()
        for t in threads:
            t.join()


def test_malformed_metadata(grpc_stub):
    """Invalid header chars raise ``ValueError`` instead of ``RpcError``."""
    bad_meta = (("bad\nkey", "value"),)
    with pytest.raises(ValueError):
        grpc_stub.Generate(grpc_api_pb2.GenerateRequest(prompt="hi"), metadata=bad_meta)
