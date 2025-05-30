# llm_local/workers/llm_large/worker.py
import os, json, redis, time
from uuid import uuid4

QUEUE_IN = "jobs.big"
REDIS_URL = os.environ.get("REDIS_URL", "redis://localhost:6379/9")  # default → DB 9
r = redis.Redis.from_url(REDIS_URL)

def generate(prompt: str) -> str:
    # Platzhalter – hier würde mistral-inference laufen
    return f"[Mistral 7B stub] {prompt}"

def main():
    print("🚀 big-worker listening on", QUEUE_IN)
    while True:
        _, raw = r.blpop(QUEUE_IN, timeout=0)  # blocking pop 
        job = json.loads(raw)
        result = generate(job["prompt"])
        r.set(f"result:{job['id']}", result, ex=30)  # auto-expire 30 s 

if __name__ == "__main__":
    main()
