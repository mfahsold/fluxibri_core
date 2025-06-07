import importlib
import json
import time

import pytest

from tests.conftest import bg_process
from fluxibri import init_logging_and_metrics


@pytest.mark.worker
def test_worker_skips_invalid_payload(running_redis, monkeypatch):
    worker_small = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_small"))
    monkeypatch.setattr(worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False)

    init_logging_and_metrics()
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)

    with bg_process(worker_small.worker_small_main):
        running_redis.xadd("jobs.small", {"data": "{"})
        running_redis.xadd("jobs.small", {"data": json.dumps({"prompt": "hi"})})

        t0 = time.time()
        while time.time() - t0 < 3:
            info = running_redis.xpending("jobs.small", "wrk-small")
            if info.get("pending", 0) == 0:
                break
            time.sleep(0.05)

    assert not running_redis.keys("result:*")
