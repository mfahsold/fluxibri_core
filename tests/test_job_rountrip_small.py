import json, logging, os, random, threading, time, uuid

import pytest, redis
from llm_local.workers.small_phi.worker import main as small_worker
from tests.conftest import randstr

REDIS_URL = os.getenv("REDIS_URL", "redis://localhost:6379/0")
r = redis.Redis.from_url(REDIS_URL)

@pytest.mark.skipif(r.ping() is False, reason="Redis not reachable")
def test_job_roundtrip_small(caplog):
    if not any(t.name == "small-worker" for t in threading.enumerate()):
        threading.Thread(target=small_worker, daemon=True, name="small-worker").start()

    n_jobs = random.randint(2, 5)
    job_ids = [str(uuid.uuid4()) for _ in range(n_jobs)]
    for jid in job_ids:
        prompt = f"ping {randstr()}"
        r.rpush("jobs.small", json.dumps({"id": jid, "prompt": prompt}))
        logging.debug("PUSH small %s  %s", jid, prompt)

    t0 = time.time()
    for jid in job_ids:
        while not (val := r.get(f"result:{jid}")):
            assert time.time() - t0 < 3, "timeout"
            time.sleep(0.05)
        logging.debug("POP  small %s  %s", jid, val)
        assert b"[Phi-3 stub]" in val
