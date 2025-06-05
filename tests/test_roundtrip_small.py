import importlib
import json
import time

import pytest

from fluxibri.orchestrator.grpc_server import run_server
from tests.conftest import bg_process
from fluxibri import init_logging_and_metrics


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_job_roundtrip_small(running_redis, free_port, monkeypatch, fake_openai_module):
    worker_small = importlib.reload(
        importlib.import_module("fluxibri.llm_service.worker_small")
    )
    monkeypatch.setattr(
        worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False
    )

    host = "127.0.0.1"
    port = free_port

    init_logging_and_metrics()
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)
    with bg_process(run_server, host=host, port=port), bg_process(
        worker_small.worker_small_main
    ):
        jobs = [
            {"job_id": str(i), "prompt": p} for i, p in enumerate(["foo", "bar", "baz"])
        ]
        for job in jobs:

            running_redis.xadd("jobs.small", {"data": json.dumps(job)})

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
    assert info.get("pending", 0) == 0
