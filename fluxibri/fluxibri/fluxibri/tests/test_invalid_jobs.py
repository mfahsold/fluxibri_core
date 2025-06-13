import importlib
import json
import time

import pytest

from tests.conftest import bg_process
from fluxibri import init_logging_and_metrics


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_malformed_jobs_are_acked(running_redis, monkeypatch, fake_openai_module):
    worker_small = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_small"))
    monkeypatch.setattr(worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False)

    init_logging_and_metrics()
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)
    with bg_process(worker_small.worker_small_main):
        running_redis.xadd("jobs.small", {"data": "{invalid"})
        running_redis.xadd("jobs.small", {"data": json.dumps({"prompt": "hi"})})
        time.sleep(0.5)
        keys = running_redis.keys("result:*")
        info = running_redis.xpending("jobs.small", "wrk-small")
    assert not keys
    assert info.get("pending", 0) == 0
