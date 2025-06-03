#!/usr/bin/env bash
set -e

# 1. Starte Docker-Compose mit Service worker_small und Redis
docker-compose -f deploy/compose/docker-compose.yml up -d worker_small redis

# 2. Warte, dass Service bereit ist (Health-Endpoint  oder Poll auf Redis)
sleep 2

# 3. Führe den Job-Roundtrip-Test im Container aus
docker-compose -f deploy/compose/docker-compose.yml exec worker_small \
    pytest tests/test_job_roundtrip_small.py -q

# 4. Bereinige
docker-compose -f deploy/compose/docker-compose.yml down
