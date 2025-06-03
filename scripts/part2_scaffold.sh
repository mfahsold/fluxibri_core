#!/usr/bin/env bash
set -euo pipefail

echo "🔧  LLM-Local scaffold – part 2"

# 1. Leere Ordner & __init__.py anlegen (falls fehlen)
for d in \
  src/llm_local/workers/llm_large \
  src/llm_local/workers/websearch \
  src/llm_local/rpc \
  src/llm_local/embeddings/models \
  ; do
  mkdir -p "$d"
  touch "$d/__init__.py"
done

# 2. Platzhalter-Module erzeugen
cat > src/llm_local/workers/llm_large/worker.py <<'PY'
"""Big-LLM Worker (Stub).  Wird via BLPOP auf `jobs.big` getriggert."""
import os, time, json, redis
QUEUE_IN, QUEUE_OUT = "jobs.big", "results"

def _connect():
    return redis.from_url(os.getenv("REDIS_URL", "redis://localhost:6379/0"))

def generate(prompt: str) -> str:           # Sync-API (für Tests)
    return f"[Mistral-stub] {prompt}"

def main():
    r = _connect()
    print("big-worker ready ⇒", QUEUE_IN)
    while True:
        _, raw = r.blpop(QUEUE_IN)
        job = json.loads(raw)
        job_id = job["id"]; prompt = job["prompt"]
        out = {"id": job_id, "text": generate(prompt)}
        r.hset(f"result:{job_id}", mapping=out)
PY

cat > src/llm_local/workers/websearch/agent.py <<'PY'
"""Web-Search Agent (Stub) – liefert immer fixen Text."""
def search(query: str, k: int = 5) -> str:
    return f"[websearch-stub] no hits for «{query}»"
PY
chmod +x src/llm_local/workers/*/worker.py
echo "✅  Scaffold complete."
