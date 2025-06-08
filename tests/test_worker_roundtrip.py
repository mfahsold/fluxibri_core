import importlib
import json
import sys
import time
import types
from contextlib import contextmanager

import pytest

from tests.conftest import bg_process
from fluxibri.orchestrator import service_impl
from fluxibri import init_logging_and_metrics
from tests import fake_openai


@pytest.fixture()
def running_worker_small(running_redis, monkeypatch):
    worker_small = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_small"))
    monkeypatch.setattr(worker_small, "_MODEL", worker_small._DummySmallModel(), raising=False)
    running_redis.xgroup_create("jobs.small", "wrk-small", id="0", mkstream=True)

    @contextmanager
    def _run():
        with bg_process(worker_small.worker_small_main):
            yield

    return _run


@pytest.fixture()
def running_worker_big(running_redis, monkeypatch, fake_openai_module):
    monkeypatch.setitem(
        sys.modules,
        "transformers",
        types.SimpleNamespace(pipeline=fake_openai.fake_pipeline),
    )
    worker_big = importlib.reload(importlib.import_module("fluxibri.llm_service.worker_big"))

    def _fake_gen(prompt, **_kw):
        return [{"generated_text": f"DUMMY_BIG_RESPONSE :: {prompt}"}]

    monkeypatch.setattr(worker_big, "_generator", _fake_gen, raising=False)
    running_redis.xgroup_create("jobs.big", "wrk-big", id="0", mkstream=True)

    @contextmanager
    def _run():
        with bg_process(worker_big.worker_big_main):
            yield

    return _run


_WORKERS = {
    "small": "running_worker_small",
    "big": "running_worker_big",
}


@pytest.mark.integration
@pytest.mark.usefixtures("redis_server")
@pytest.mark.parametrize("name,runner", _WORKERS.items())
@pytest.mark.worker
def test_worker_roundtrip(name, runner, request, running_redis, monkeypatch):
    run_worker = request.getfixturevalue(runner)
    init_logging_and_metrics()

    if name == "small":
        xadd_calls = []
        orig_xadd = running_redis.xadd

        def spy_xadd(stream, fields):
            xadd_calls.append((stream, fields))
            return orig_xadd(stream, fields)

        monkeypatch.setattr(running_redis, "xadd", spy_xadd)
        service = service_impl.LLMServiceImpl()
        service._redis = running_redis
        jobs = [{"job_id": str(i), "prompt": p} for i, p in enumerate(["foo", "bar", "baz"])]
    else:
        jobs = [{"job_id": "42", "prompt": "hello"}]

    with run_worker():
        assert running_redis.get(f"jobs.{name}:alive") == "1"
        if name == "small":
            for job in jobs:
                service._enqueue_job(job, use_big=False)
        else:
            running_redis.xadd("jobs.big", {"data": json.dumps(jobs[0])})

        results = []
        result_values = {}
        t0 = time.time()
        while len(results) < len(jobs) and time.time() - t0 < (9 if name == "big" else 2):
            for job in jobs:
                key = f"result:{job['job_id']}"
                if key in results:
                    continue
                item = running_redis.brpop(key, timeout=0.1)
                if item:
                    results.append(key)
                    result_values[key] = item[1]

        info = running_redis.xpending(f"jobs.{name}", f"wrk-{name}")

    assert len(results) == len(jobs)
    assert info.get("pending", 0) == 0
    if name == "big":
        payload = result_values[f"result:{jobs[0]['job_id']}"]
        assert json.loads(payload)["output"] == f"DUMMY_BIG_RESPONSE :: {jobs[0]['prompt']}"
    else:
        assert len(xadd_calls) == len(jobs)
        for call, job in zip(xadd_calls, jobs, strict=True):
            assert call[0] == "jobs.small"
            assert call[1]["data"] == json.dumps(job)

