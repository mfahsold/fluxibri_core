import json, logging, threading, time, uuid

import pytest, redis
from concurrent.futures import ThreadPoolExecutor, as_completed
from llm_local.workers.llm_large.worker import main as big_worker
from tests.conftest import randstr

REDIS_URL = "redis://localhost:6379/9"
r = redis.Redis.from_url(REDIS_URL)

@pytest.mark.skipif(r.ping() is False, reason="Redis not reachable")
def test_big_worker(caplog):
    threading.Thread(target=big_worker, daemon=True, name="big-worker").start()

    def _roundtrip(prompt: str) -> bytes:
        jid = str(uuid.uuid4())
        r.rpush("jobs.big", json.dumps({"id": jid, "prompt": prompt}))
        logging.debug("PUSH big %s  %s", jid, prompt)
        t0 = time.time()
        while not (val := r.get(f"result:{jid}")):
            assert time.time() - t0 < 3, "timeout"
            time.sleep(0.05)
        logging.debug("POP  big %s  %s", jid, val)
        return val

    prompts = [f"ping {randstr()}" for _ in range(3)]
    with ThreadPoolExecutor(max_workers=3) as exe:
        futs = [exe.submit(_roundtrip, p) for p in prompts]
        for fut in as_completed(futs):
            assert b"Mistral" in fut.result()
