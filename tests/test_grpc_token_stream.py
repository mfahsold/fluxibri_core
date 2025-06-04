import itertools

from llm_local.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc


def test_grpc_token_stream(grpc_stub):
    assert isinstance(grpc_stub, grpc_api_pb2_grpc.LLMServiceStub)

    request = grpc_api_pb2.GenerateRequest(
        prompt="hello",
        max_tokens=5,
        temperature=0.0,
    )
    responses = list(itertools.islice(grpc_stub.GenerateStream(request), 10))
    
    assert responses
    assert responses[-1].eos is True
