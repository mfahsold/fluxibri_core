#!/usr/bin/env bash
# Mini‑Wrapper für einen In‑Process‑Redis ≥ 6.2 (RAM‑only, keine Persistenz)
set -euo pipefail

exec redis-server "$PWD/redis.conf" \
     --save "" \
     --appendonly no
