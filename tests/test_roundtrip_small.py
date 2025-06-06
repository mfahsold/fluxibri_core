import importlib
import json
import time

import pytest

from tests.conftest import bg_process
from fluxibri.orchestrator import service_impl
from fluxibri import init_logging_and_metrics


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_job_roundtrip_small(running_redis, monkeypatch, fake_openai_module):
    worker_small = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_small"))
    monkeypatch.setattr(worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False)

    init_logging_and_metrics()
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)
    service = service_impl.LLMServiceImpl()
    service._redis = running_redis

    xadd_calls: list[tuple[str, dict[str, str]]] = []
    orig_xadd = running_redis.xadd

    def spy_xadd(name: str, fields: dict[str, str]):
        xadd_calls.append((name, fields))
        return orig_xadd(name, fields)

    monkeypatch.setattr(running_redis, "xadd", spy_xadd)

    with bg_process(worker_small.worker_small_main):
        jobs = [{"job_id": str(i), "prompt": p} for i, p in enumerate(["foo", "bar", "baz"])]
        # Heartbeat should be set by the worker loop
        assert running_redis.get("jobs.small:alive") == "1"
        for job in jobs:
            service._enqueue_job(job, use_big=False)

        results = []
        t0 = time.time()
        while len(results) < len(jobs) and time.time() - t0 < 2:
            for job in jobs:
                key = f"result:{job['job_id']}"
                payload = running_redis.get(key)
                if payload and key not in results:
                    results.append(key)
            time.sleep(0.05)

        info = running_redis.xpending("jobs.small", "wrk-small")
    assert len(results) == len(jobs)
    assert len(xadd_calls) == len(jobs)
    for call, job in zip(xadd_calls, jobs, strict=True):
        assert call[0] == "jobs.small"
        assert call[1]["data"] == json.dumps(job)
    assert info.get("pending", 0) == 0
