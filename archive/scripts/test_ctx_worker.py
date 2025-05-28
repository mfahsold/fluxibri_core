# scripts/test_ctx_worker.py
from api_clients.redis_helper import RedisHelper
import uuid
import time

redis = RedisHelper("redis://127.0.0.1:6379/0")
prompt = "Was ist Retrieval-Augmented Generation?"

job_id = str(uuid.uuid4())
redis.publish("llm:jobs_ctx", {"id": job_id, "prompt": prompt})

for _ in range(10):
    msg = redis.pop_json("llm:jobs_small")
    if msg and msg.get("id") == job_id:
        print("Kontext erfolgreich erstellt:\n", msg["prompt"])
        break
    time.sleep(0.5)
else:
    print("❌ Kontext-Worker hat nicht geantwortet.")
