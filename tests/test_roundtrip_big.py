"""Integration test verifying big worker Redis roundtrip."""

import importlib
import json
import sys
import time
import types

import pytest

from tests.conftest import bg_process
from fluxibri import init_logging_and_metrics
from tests import fake_openai


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_job_roundtrip_big(running_redis, monkeypatch, fake_openai_module):
    monkeypatch.setitem(
        sys.modules,
        "transformers",
        types.SimpleNamespace(pipeline=fake_openai.fake_pipeline),
    )
    worker_big = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_big"))

    def _fake_gen(prompt, **_kw):
        return [{"generated_text": f"DUMMY_BIG_RESPONSE :: {prompt}"}]

    monkeypatch.setattr(worker_big, "_generator", _fake_gen, raising=False)

    init_logging_and_metrics()
    running_redis.xgroup_create("jobs.big", "wrk-big", id="0", mkstream=True)
    with bg_process(worker_big.worker_big_main):
        job = {"job_id": "42", "prompt": "hello"}

        # Heartbeat should be set by the worker loop
        assert running_redis.get("jobs.big:alive") == "1"

        running_redis.xadd("jobs.big", {"data": json.dumps(job)})

        key = f"result:{job['job_id']}"
        payload = None
        t0 = time.time()
        while time.time() - t0 < 9 and payload is None:
            payload = running_redis.get(key)
            if not payload:
                time.sleep(0.05)

        info = running_redis.xpending("jobs.big", "wrk-big")

    assert payload is not None
    data = json.loads(payload)
    assert data.get("output") == f"DUMMY_BIG_RESPONSE :: {job['prompt']}"
    assert info.get("pending", 0) == 0
