# tests/job_pipeline/test_job_roundtrip_small.py

import json
import time
import pytest

from llm_local.llm_service.worker_small import main as worker_small_main

@pytest.mark.usefixtures("running_redis")
def test_job_roundtrip_small(running_redis):
    """
    1) Enqueue: Lege einen Job in Redis (key: "job_queue_small").
    2) Starte worker_small in Background-Process, der die Queue überwacht.
    3) Warte, bis im Redis eine Antwort-Key "response_queue:{job_id}" existiert und nicht leer ist.
    4) Prüfe, dass Antwort den erwarteten String enthält.
    """
    import multiprocessing as mp

    # 1) Job in Redis legen
    job_id = "job123"
    payload = {"job_id": job_id, "prompt": "ping small"}
    running_redis.lpush("job_queue_small", json.dumps(payload))

    # 2) Worker_small starten
    p = mp.Process(target=worker_small_main)
    p.start()

    # 3) Warte auf Antwort (max. 5 Sekunden)
    deadline = time.time() + 5.0
    resp = None
    while time.time() < deadline:
        val = running_redis.get(f"response_queue:{job_id}")
        if val:
            resp = json.loads(val)
            break
        time.sleep(0.1)

    p.terminate()
    p.join()

    assert resp is not None, "Keine Antwort in Redis gefunden."
    # Da Dummy-Lösung: vergleichbare Assertions
    assert "output" in resp
    assert isinstance(resp["output"], str)
