import contextlib, logging, socket, time
from concurrent.futures import ThreadPoolExecutor, as_completed

import grpc, pytest
from llm_local.orchestrator.grpc_server import serve_grpc
from llm_local.orchestrator import grpc_api_pb2 as pb2
from llm_local.orchestrator import grpc_api_pb2_grpc as pbg

PROMPTS = ["hi", "status?", "echo-test", "latency"]

def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]

@contextlib.contextmanager
def _grpc_server():
    port = _free_port()
    server = serve_grpc(wait=False, host="127.0.0.1", port=port)
    server.start()
    try:
        yield f"127.0.0.1:{port}"
    finally:
        server.stop(grace=None)

@pytest.mark.parametrize("concurrency", [1, 4])
def test_ping_and_generate(concurrency: int, caplog):
    with _grpc_server() as addr:
        stub = pbg.LLMServiceStub(grpc.insecure_channel(addr))

        def _call(prompt: str) -> float:
            t0 = time.time()
            assert stub.Ping(pb2.PingRequest()).msg == "pong"
            reply = stub.Generate(pb2.TextPrompt(prompt=prompt))
            assert prompt in reply.text and "[stub]" in reply.text
            latency = time.time() - t0
            logging.debug("RPC %s  %.3fs  %s", prompt, latency, reply.text)
            return latency

        with ThreadPoolExecutor(max_workers=concurrency) as exe:
            futs = [exe.submit(_call, p) for p in PROMPTS]
            for fut in as_completed(futs):
                assert fut.result() < 0.5
