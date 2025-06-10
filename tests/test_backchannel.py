import importlib
import json
import types
import time

import pytest

from tests.conftest import bg_process
from fluxibri import init_logging_and_metrics
from fluxibri.orchestrator.grpc_server import run_server


class DummyRetriever:
    def search(self, *_a, **_kw):
        return [types.SimpleNamespace(text="ctx", metadata={})]


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_backchannel_roundtrip(running_redis, monkeypatch, free_port):
    monkeypatch.setenv("ENABLE_BACKCHANNEL", "true")
    monkeypatch.setenv("ORCHESTRATOR_GRPC_PORT", str(free_port))
    monkeypatch.setattr(
        "fluxibri.retriever.builder.get_retriever",
        lambda: DummyRetriever(),
    )

    worker_small = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_small"))
    monkeypatch.setattr(worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False)

    init_logging_and_metrics()
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)

    with bg_process(run_server, host="127.0.0.1", port=free_port), bg_process(
        worker_small.worker_small_main
    ):
        job_id = "test1"
        worker_small.wait_for_backchannel()
        worker_small.send_backchannel_request(job_id, "q", 1)
        ctx_key = f"ctx:{job_id}"
        payload = None
        start = time.time()
        while time.time() - start < 5 and payload is None:
            payload = running_redis.get(ctx_key)
            if payload is None:
                time.sleep(0.05)

    assert payload is not None
    assert json.loads(payload)[0] == "ctx"
