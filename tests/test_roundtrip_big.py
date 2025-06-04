"""Integration test verifying big worker Redis roundtrip."""

import json
import time

import pytest

from llm_local.llm_service.worker_big import worker_big_main
from tests.conftest import bg_process


@pytest.mark.integration
@pytest.mark.usefixtures("running_redis")
def test_job_roundtrip_big(running_redis, monkeypatch):
    monkeypatch.setattr(
        "llm_local.llm_service.worker_big.generate",
        lambda prompt: f"DUMMY_BIG_RESPONSE :: {prompt}",
    )

    with bg_process(worker_big_main):
        job = {"job_id": "42", "prompt": "hello"}
        running_redis.rpush("job_queue_big", json.dumps(job))

        key = f"response_queue:{job['job_id']}"
        payload = None
        t0 = time.time()
        while time.time() - t0 < 2 and payload is None:
            payload = running_redis.get(key)
            if not payload:
                time.sleep(0.05)

    assert payload is not None
    data = json.loads(payload)
    assert data.get("output") == f"DUMMY_BIG_RESPONSE :: {job['prompt']}"
