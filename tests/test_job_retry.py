import time
import fakeredis
import redis

from llm_local.common.health import start_heartbeat

from llm_local.common import queue as rq


def test_pending_job_retried_on_crash(monkeypatch):
    client = fakeredis.FakeRedis(decode_responses=True)
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)

    stream = "jobs.test"
    group = "workers"
    client.xgroup_create(stream, group, id="0", mkstream=True)
    job_id = rq.enqueue_job(client, stream, {"prompt": "hi"})

    # worker A reads but crashes before ack
    msg = rq.dequeue_job(client, stream, group, "A")
    assert msg[0] == job_id
    # no ack -> pending
    assert client.xpending(stream, group)["pending"] == 1

    # reschedule to worker B
    claimed = list(rq.reschedule_pending(client, stream, group, "B"))
    assert claimed[0][0] == job_id
    rq.acknowledge_job(client, stream, group, job_id)
    assert client.xpending(stream, group)["pending"] == 0


def test_reschedule_after_heartbeat_expired(monkeypatch):
    client = fakeredis.FakeRedis(decode_responses=True)
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)

    stream = "jobs.hb"
    group = "grp"
    client.xgroup_create(stream, group, id="0", mkstream=True)
    job_id = rq.enqueue_job(client, stream, {"prompt": "hb"})

    # record heartbeat with short TTL
    start_heartbeat("worker:A", ttl=1, interval=10)
    rq.dequeue_job(client, stream, group, "A")

    time.sleep(1.2)
    claimed = list(rq.reschedule_if_dead(client, stream, group, "worker:A", consumer="B"))
    assert claimed and claimed[0][0] == job_id
    rq.acknowledge_job(client, stream, group, job_id)
    assert client.xpending(stream, group)["pending"] == 0
