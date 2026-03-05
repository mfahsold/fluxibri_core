#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 ]]; then
  echo "usage: $0 <backup.sql|backup.sql.gz>"
  exit 1
fi

INPUT="$1"
if [[ ! -f "$INPUT" ]]; then
  echo "error: file not found: $INPUT"
  exit 1
fi

echo "[restore] restoring from ${INPUT}"

if [[ "$INPUT" == *.gz ]]; then
  gzip -dc "$INPUT" | docker exec -i fluxibri-pgvector psql -U brain_user -d open_brain
else
  cat "$INPUT" | docker exec -i fluxibri-pgvector psql -U brain_user -d open_brain
fi

echo "[restore] done"
