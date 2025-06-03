#!/usr/bin/env bash
# tests/job_pipeline/test_job_roundtrip_big.sh
# Dieses Shell-Skript testet den Big-Worker komplett per Docker (CI-fähig).

set -e

# 1) Baue das Worker-BIG-Docker-Image (Dockerfile im llm_local/llm_service)
docker build -t llm_local_worker_big -f llm_local/llm_service/Dockerfile .

# 2) Starte Redis (muss bereits laufen – z. B. via `brew services start redis`).

# 3) Starte den Container im Hintergrund, der worker_big_main() ausführt.
docker run -d --name test_big_worker \
  -e REDIS_HOST=host.docker.internal -e REDIS_PORT=6379 \
  llm_local_worker_big

# 4) Enqueue: Lege Job in Redis
JOB_ID="jobABC"
PAYLOAD="{\"job_id\":\"$JOB_ID\",\"prompt\":\"ping big\"}"
redis-cli lpush job_queue_big "$PAYLOAD"

# 5) Warte maximal 10 Sekunden auf Antwort
for i in {1..50}; do
  RESP=$(redis-cli get response_queue:"$JOB_ID")
  if [ -n "$RESP" ]; then
    echo "Antwort: $RESP"
    break
  fi
  sleep 0.2
done

if [ -z "$RESP" ]; then
  echo "Fehler: Keine Antwort vom worker_big."
  exit 1
fi

# 6) Cleanup
docker rm -f test_big_worker
