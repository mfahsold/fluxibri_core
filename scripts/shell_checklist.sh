#!/bin/bash
set -e

echo "## Redis-Container"
docker rm -f redis-stack >/dev/null 2>&1 || true
docker run -d --name redis-stack -p 6379:6379 redis/redis-stack-server:latest >/dev/null

echo "## pkg-config llama"
if pkg-config --exists llama; then
  echo "llama.pc found"
else
  echo "\u2192 llama.pc fehlt – Llama-Bibliothek neu bauen/installieren"
fi

echo "## ffmpeg-Dummy"
if ./testbin/ffmpeg-dummy >/dev/null 2>&1; then
  echo "dummy ok"
else
  echo "\u2192 dummy ffmpeg fehlt oder produziert kein PNG"
fi

echo "## Worker/Orchestrator/MemVid"
go test ./pkg/simpleworker ./cmd/worker_big ./pkg/orchestrator ./pkg/memvid
