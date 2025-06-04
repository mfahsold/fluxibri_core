import itertools

from llm_local.orchestrator import grpc_api_pb2


def test_grpc_token_stream(grpc_stub):
    request = grpc_api_pb2.GenerateRequest(
        prompt="hello",
        max_tokens=5,
        temperature=0.0,
    )
    responses = list(itertools.islice(grpc_stub.GenerateStream(request), 10))
    assert responses
    assert responses[-1].eos is True