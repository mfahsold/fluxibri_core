import json
from pathlib import Path

import pytest

from fluxibri.orchestrator import grpc_api_pb2
from fluxibri.orchestrator.service_impl import LLMServiceImpl


@pytest.mark.contract
def test_llmservice_contract() -> None:
    """Verify LLMServiceImpl against the pact contract."""
    pact_file = Path(__file__).resolve().parent / "pacts" / "llmservice.json"
    contract = json.loads(pact_file.read_text())
    impl = LLMServiceImpl()

    for interaction in contract.get("interactions", []):
        service = interaction["request"]["service"].split("/")[-1]
        req_content = interaction["request"]["content"]
        if service == "Generate":
            req = grpc_api_pb2.GenerateRequest(**req_content)
            resp = impl.Generate(req)
            exp = interaction["response"]["content"]
            assert resp.output_text == exp["output_text"]
            assert resp.eos == exp["eos"]
        elif service == "GenerateStream":
            req = grpc_api_pb2.GenerateRequest(**req_content)
            got = list(impl.GenerateStream(req))
            exp_stream = [
                grpc_api_pb2.GenerateResponse(**item)
                for item in interaction["response"]["content"]
            ]
            assert len(got) == len(exp_stream)
            for g, e in zip(got, exp_stream, strict=False):
                assert g.output_text == e.output_text
                assert g.eos == e.eos
        elif service == "Ping":
            req = grpc_api_pb2.PingRequest(**req_content)
            resp = impl.Ping(req)
            exp = interaction["response"]["content"]
            assert resp.msg == exp["msg"]
        elif service == "WakeWorker":
            req = grpc_api_pb2.WakeWorkerRequest(**req_content)
            resp = impl.WakeWorker(req)
            exp = interaction["response"]["content"]
            assert resp.awake == exp["awake"]
        else:
            raise AssertionError(f"Unknown service {service}")

