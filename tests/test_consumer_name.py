import importlib
import json
import time

import pytest

from tests.conftest import bg_process


def _prepare_small(monkeypatch):
    worker_small = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_small"))
    monkeypatch.setattr(worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False)
    return worker_small


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_custom_consumer_name_small(running_redis, monkeypatch):
    worker_small = _prepare_small(monkeypatch)
    consumer = "pytest-small"
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)

    with bg_process(lambda: worker_small.worker_small_main(consumer_name=consumer)):
        job = {"job_id": "1", "prompt": "hi"}
        running_redis.xadd("jobs.small", {"data": json.dumps(job)})
        key = f"result:{job['job_id']}"
        payload = None
        t0 = time.time()
        while time.time() - t0 < 2 and payload is None:
            payload = running_redis.get(key)
            if not payload:
                time.sleep(0.05)

    consumers = running_redis.xinfo_consumers("jobs.small", "wrk-small")
    names = [c["name"] for c in consumers]
    assert consumer in names


def _prepare_big(monkeypatch, fake_openai_module):
    import sys
    import types

    monkeypatch.setitem(
        sys.modules,
        "transformers",
        types.SimpleNamespace(pipeline=fake_openai_module.fake_pipeline),
    )
    worker_big = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_big"))
    monkeypatch.setattr(
        worker_big, "_generator", lambda p, **_: [{"generated_text": p}], raising=False
    )
    return worker_big


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
def test_custom_consumer_name_big(running_redis, monkeypatch, fake_openai_module):
    worker_big = _prepare_big(monkeypatch, fake_openai_module)
    consumer = "pytest-big"
    running_redis.xgroup_create("jobs.big", "wrk-big", id="0", mkstream=True)

    with bg_process(lambda: worker_big.worker_big_main(consumer_name=consumer)):
        job = {"job_id": "2", "prompt": "hello"}
        running_redis.xadd("jobs.big", {"data": json.dumps(job)})
        key = f"result:{job['job_id']}"
        payload = None
        t0 = time.time()
        while time.time() - t0 < 2 and payload is None:
            payload = running_redis.get(key)
            if not payload:
                time.sleep(0.05)

    consumers = running_redis.xinfo_consumers("jobs.big", "wrk-big")
    names = [c["name"] for c in consumers]
    assert consumer in names
