import importlib
import json

import pytest

from tests.conftest import bg_process


@pytest.mark.worker
def test_worker_big_adds_context(running_redis, monkeypatch, fake_openai_module):
    worker_big = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_big"))

    def _fake_gen(prompt, **_kw):
        return [{"generated_text": f"ANSWER::{prompt}"}]

    class DummyStub:
        def Retrieve(self, request):
            Doc = worker_big.grpc_api_pb2.Document
            return worker_big.grpc_api_pb2.RetrievalResponse(
                results=[Doc(doc_id="1", content="ctx", metadata="")]
            )

    monkeypatch.setattr(worker_big, "_generator", _fake_gen, raising=False)
    monkeypatch.setattr(worker_big, "_retriever_stub", DummyStub(), raising=False)

    running_redis.xgroup_create("jobs.big", "wrk-big", id="0", mkstream=True)

    with bg_process(worker_big.worker_big_main):
        job = {"job_id": "99", "prompt": "[CTX] question"}
        running_redis.xadd("jobs.big", {"data": json.dumps(job)})

        key = f"result:{job['job_id']}"
        ctx_key = f"ctx:{job['job_id']}"
        payload = None
        ctx_payload = None
        import time

        t0 = time.time()
        while time.time() - t0 < 5 and (payload is None or ctx_payload is None):
            payload = running_redis.get(key)
            ctx_payload = running_redis.get(ctx_key)
            if not payload or not ctx_payload:
                time.sleep(0.05)

    assert payload is not None
    assert ctx_payload is not None
    assert json.loads(ctx_payload)[0] == "ctx"


@pytest.mark.worker
def test_request_context_calls_stub(monkeypatch):
    worker_big = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_big"))

    called = {}

    class DummyStub:
        def Retrieve(self, request):
            called["q"] = request.query_text
            Doc = worker_big.grpc_api_pb2.Document
            return worker_big.grpc_api_pb2.RetrievalResponse(
                results=[Doc(doc_id="1", content="ctx", metadata="")]
            )

    monkeypatch.setattr(worker_big, "_retriever_stub", DummyStub(), raising=False)
    docs = worker_big.request_context("hi", 1)
    assert called["q"] == "hi"
    assert docs and docs[0].content == "ctx"
